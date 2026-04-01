package core

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"plugin-system/proto"
	"strings"
	"sync"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
)

// PluginStatus 插件的当前状态
type PluginStatus string

const (
	StatusStarting PluginStatus = "starting"
	StatusRunning  PluginStatus = "running"
	StatusStopped  PluginStatus = "stopped"
	StatusError    PluginStatus = "error"
)

// ExecutionResult 插件执行结果的持久化模型
type ExecutionResult struct {
	PluginName string
	Input      map[string]any
	Output     map[string]any
	Error      string
	Timestamp  time.Time
}

// LoadedPlugin 描述一个已加载的插件
type LoadedPlugin struct {
	Name        string
	Version     string
	Description string
	Path        string       // 插件二进制文件的路径
	Status      PluginStatus // 插件状态
	Client      proto.PluginServiceClient
	Conn        *grpc.ClientConn
	Process     *exec.Cmd // 对应的插件进程
	Port        int
}

// Manager 插件管理器，负责插件的生命周期
type Manager struct {
	mu            sync.RWMutex
	plugins       map[string]*LoadedPlugin // key: 插件名称
	results       []ExecutionResult        // 执行结果持久化
	nextPort      int                      // 用于动态分配端口
	pluginPathMap map[string]string        // key: 文件路径, value: 插件名
}

// NewManager 创建一个新的插件管理器
func NewManager() *Manager {
	return &Manager{
		plugins:       make(map[string]*LoadedPlugin),
		results:       make([]ExecutionResult, 0),
		nextPort:      50051,
		pluginPathMap: make(map[string]string),
	}
}

// WatchPlugins 监听插件目录变化（简易热加载实现）
func (m *Manager) WatchPlugins(ctx context.Context, dir string) {
	ticker := time.NewTicker(2 * time.Second)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			m.scanDir(ctx, dir)
		}
	}
}

func (m *Manager) scanDir(ctx context.Context, dir string) {
	files, err := os.ReadDir(dir)
	if err != nil {
		return
	}

	currentFiles := make(map[string]bool)
	for _, f := range files {
		// 1. 过滤掉目录和非 .exe 文件
		if f.IsDir() || filepath.Ext(f.Name()) != ".exe" {
			continue
		}

		// 2. 演示：只识别特定前缀的插件（实际生产可放开此限制）
		if !strings.HasPrefix(f.Name(), "example_plugin") {
			continue
		}

		path := filepath.Join(dir, f.Name())
		currentFiles[path] = true

		// 3. 检查是否已经加载
		m.mu.RLock()
		_, exists := m.pluginPathMap[path]
		m.mu.RUnlock()

		if !exists {
			fmt.Printf("[HotLoad] Found new plugin: %s\n", f.Name())

			// 获取并递增端口（带锁保护）
			m.mu.Lock()
			port := m.nextPort
			m.nextPort++
			m.mu.Unlock()

			if err := m.Load(ctx, path, port); err != nil {
				fmt.Printf("[HotLoad Error] Failed to load %s: %v\n", f.Name(), err)
			}
		}
	}

	// 演示：卸载已删除的文件（简单逻辑）
	m.mu.Lock()
	for path, name := range m.pluginPathMap {
		if !currentFiles[path] {
			fmt.Printf("[HotUnload] Plugin file removed: %s\n", path)
			if p, ok := m.plugins[name]; ok {
				p.Conn.Close()
				p.Process.Process.Kill()
				delete(m.plugins, name)
			}
			delete(m.pluginPathMap, path)
		}
	}
	m.mu.Unlock()
}

// Load 加载并启动一个插件进程
func (m *Manager) Load(ctx context.Context, pluginPath string, port int) error {
	// 1. 启动插件二进制进程
	cmd := exec.CommandContext(ctx, pluginPath, fmt.Sprintf("--port=%d", port))
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("failed to start plugin process: %w", err)
	}

	// 2. 建立 gRPC 连接 (带有重试机制)
	address := fmt.Sprintf("localhost:%d", port)
	var conn *grpc.ClientConn
	var err error

	for i := 0; i < 5; i++ {
		conn, err = grpc.NewClient(address,
			grpc.WithTransportCredentials(insecure.NewCredentials()),
		)
		if err == nil {
			// 检查连接状态，确保插件服务已就绪
			ctxTimeout, cancel := context.WithTimeout(ctx, 2*time.Second)
			defer cancel()

			// 通过获取元数据来验证连接是否真正可用
			client := proto.NewPluginServiceClient(conn)
			_, err = client.GetMetadata(ctxTimeout, &proto.GetMetadataRequest{})
			if err == nil {
				break
			}
			conn.Close()
		}
		time.Sleep(500 * time.Millisecond)
	}

	if err != nil {
		cmd.Process.Kill()
		return fmt.Errorf("failed to connect to plugin gRPC server: %w", err)
	}

	client := proto.NewPluginServiceClient(conn)

	// 3. 获取插件元数据
	resp, err := client.GetMetadata(ctx, &proto.GetMetadataRequest{})
	if err != nil {
		conn.Close()
		cmd.Process.Kill()
		return fmt.Errorf("failed to get plugin metadata: %w", err)
	}

	// 4. 保存到管理器
	lp := &LoadedPlugin{
		Name:        resp.Name,
		Version:     resp.Version,
		Description: resp.Description,
		Path:        pluginPath,
		Status:      StatusRunning,
		Client:      client,
		Conn:        conn,
		Process:     cmd,
		Port:        port,
	}

	m.mu.Lock()
	m.plugins[lp.Name] = lp
	m.pluginPathMap[pluginPath] = lp.Name
	m.mu.Unlock()

	return nil
}

// SaveResult 保存执行结果
func (m *Manager) SaveResult(result ExecutionResult) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.results = append(m.results, result)
	fmt.Printf("[Persistence] Saved execution result for plugin: %s\n", result.PluginName)
}

// Close 关闭管理器，优雅地停止所有插件
func (m *Manager) Close() {
	m.mu.Lock()
	defer m.mu.Unlock()

	for _, p := range m.plugins {
		if p.Conn != nil {
			p.Conn.Close()
		}
		if p.Process != nil && p.Process.Process != nil {
			p.Process.Process.Kill()
		}
		p.Status = StatusStopped
	}
}

// GetPlugin 获取一个插件实例
func (m *Manager) GetPlugin(name string) (*LoadedPlugin, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()

	p, ok := m.plugins[name]
	if !ok {
		return nil, fmt.Errorf("plugin %s not found", name)
	}
	return p, nil
}
