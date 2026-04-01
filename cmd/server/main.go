package main

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"plugin-system/core"
	"plugin-system/proto"
	"syscall"
	"time"

	"google.golang.org/protobuf/types/known/structpb"
)

func main() {
	// 1. 初始化插件管理器
	manager := core.NewManager()
	defer manager.Close()

	// 2. 捕捉系统信号以实现优雅退出
	sigChan := make(chan os.Signal, 1)
	signal.Notify(sigChan, syscall.SIGINT, syscall.SIGTERM)

	// 3. 启动热加载监听 (进阶需求：插件热加载/热卸载)
	pluginsDir := "./plugins"
	absPluginsDir, _ := filepath.Abs(pluginsDir)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	fmt.Printf("Starting hot-load watcher in: %s\n", absPluginsDir)
	go manager.WatchPlugins(ctx, absPluginsDir)

	// 4. 示例：定时调用已加载的插件并保存结果 (进阶需求：执行结果状态保存与持久化)
	go func() {
		for {
			time.Sleep(5 * time.Second)

			p, err := manager.GetPlugin("ExamplePlugin")
			if err != nil {
				continue
			}

			fmt.Printf("--- Calling plugin: %s (%s) ---\n", p.Name, p.Version)

			inputMap := map[string]any{
				"message": "Hello from Master!",
				"value":   float64(time.Now().Second()),
			}
			input, _ := structpb.NewStruct(inputMap)

			resp, err := p.Client.Execute(context.Background(), &proto.ExecuteRequest{
				InputData: input,
			})

			if err == nil && resp.Error == "" {
				// 持久化执行结果
				manager.SaveResult(core.ExecutionResult{
					PluginName: p.Name,
					Input:      inputMap,
					Output:     resp.OutputData.AsMap(),
					Timestamp:  time.Now(),
				})
			}
		}
	}()

	// 5. 阻塞直到收到退出信号
	fmt.Println("Master program is running. Press Ctrl+C to exit.")
	<-sigChan
	fmt.Println("\nShutting down...")
}
