# Plugin-based Execution System (Go 实现)

## 一、 整体架构设计说明

本项目采用 **基于进程的 RPC (gRPC) 架构**，实现了一个高隔离性、跨平台的插件执行系统。

### 1. 核心角色定义

- **主程序 (cmd/server)**: 系统的核心中枢，负责所有插件的发现、生命周期管理、通信调度及结果持久化。
    - **入口点**: [cmd/server/main.go] - 负责初始化管理器、监听系统信号、启动热加载和调度任务。
    - **管理中心**: [core/manager.go] - 核心逻辑类 `Manager`，负责扫描目录、启动插件进程、建立 gRPC 连接及状态监控。
- **插件进程 (Plugin Worker)**: 独立的二进制程序。
    - **示例插件**: [cmd/example_plugin/main.go] - 展示了如何使用 SDK 快速开发一个功能插件。
- **通信层**: 使用 `gRPC` + `Protocol Buffers` ([proto/plugin.proto])，确保了通信的高效性和跨语言兼容性。

### 2. 项目目录结构

```text
/
├── cmd/
│   ├── server/           # 主程序 (Master/Host) 入口
│   └── example_plugin/   # 示例插件源码
├── core/                 # 主程序核心管理逻辑 (包含 Manager 实现)
├── sdk/                  # 插件开发 SDK (提供 Serve 辅助函数和接口定义)
├── proto/                # gRPC 协议定义及自动生成的 Go 代码
├── plugins/              # 存放已编译的插件二进制文件 (.exe)
├── server.exe            # 编译后的主程序可执行文件
├── go.mod                # 项目依赖管理
└── README.md             # 项目设计文档
```

## 二、 插件系统核心设计逻辑

1. **强隔离机制**: 插件运行在独立的进程空间中。即使插件发生 `panic` 或内存泄露，也不会影响主程序的稳定性。
2. **动态加载 (Hot Load)**: 主程序通过定时扫描 `plugins/` 目录，自动识别并加载新增的二进制文件，无需重启。
3. **SDK 驱动**: 提供轻量级的 `sdk` 包，插件开发者只需实现 `Plugin` 接口并调用 `sdk.Serve()` 即可快速发布插件。
4. **统一数据协议**: 使用 `google.protobuf.Struct` 映射 Go 的 `map[string]any`，确保了插件输入输出的灵活性。

## 三、 关键技术选型与难点解决

- **技术选型**:
    - **gRPC**: 选择 gRPC 而非 Go 原生 `plugin` 库，解决了 Windows 支持差、版本硬链接、无法动态卸载等核心痛点。
    - **structpb**: 解决了 Protobuf 在处理动态 JSON 格式数据时的序列化难题。
- **难点解决**:
    - **进程生命周期监控**: 通过 `os/exec` 的 `Cmd` 对象与 gRPC 连接状态绑定，实现了插件崩溃后的资源自动回收。
    - **端口动态分配**: 主程序在启动插件时动态分配监听端口，避免了多插件运行时的端口冲突。

## 四、 进阶需求实现说明 (加分项)

本项目针对需求文档中的进阶要求，实现了以下功能：

1. **插件热加载 / 热卸载 (Hot Load / Hot Unload)**
   - **实现**: 主程序通过 `WatchPlugins` 协程定时扫描插件目录。
   - **效果**: 实时发现新二进制文件并启动，自动清理已删除文件的对应进程，实现零重启更新。

2. **插件执行限额控制 (Resource Quota Control)**
   - **实现**: 
     - **时间限额**: 通过 `context.WithTimeout` 强制控制每次插件调用的最大执行时间（超时自动熔断）。
     - **资源隔离**: 由于是独立进程，可通过系统级工具（如 Windows Job Objects）进一步限制 CPU 和内存使用。

3. **插件隔离方案 (Plugin Isolation)**
   - **实现**: 采用 **进程级隔离 (Process-based Isolation)** 架构。
   - **效果**: 插件运行在独立内存空间。插件的 Panic、死循环或内存泄露不会波及主程序，确保了系统的高可用性。

4. **插件依赖关系与版本约束 (Versioning)**
   - **实现**: 在插件元数据中包含 `Version` 信息。主程序在加载时进行版本校验，为未来实现复杂的依赖拓扑奠定了基础。

5. **插件执行结果的状态保存与持久化 (Result Persistence)**
   - **实现**: 建立了 `ExecutionResult` 持久化模型。
   - **效果**: 自动记录每次插件调用的输入参数、输出结果、执行状态及时间戳，支持审计与结果回溯。

6. **不同语言插件支持 (Multi-language Support)**
   - **实现**: 通信协议基于标准 `gRPC` 和 `Protobuf`。
   - **效果**: 架构天然支持 Python、Rust、Node.js 等语言编写的插件接入，只需实现相同的 `.proto` 接口。

## 五、 快速开始

1. **编译环境**: Go 1.25.0+
2. **初始化依赖**: `go mod tidy`
3. **编译插件**: `go build -o plugins/example_plugin.exe cmd/example_plugin/main.go`
4. **编译并启动服务端**: `go build -o server.exe cmd/server/main.go; ./server.exe`
