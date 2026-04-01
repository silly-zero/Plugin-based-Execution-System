package main

import (
	"flag"
	"fmt"
	"log"
	"plugin-system/sdk"
	"strings"
)

// ExamplePlugin 是一个简单的示例插件实现
type ExamplePlugin struct{}

func (p *ExamplePlugin) Name() string {
	return "ExamplePlugin"
}

func (p *ExamplePlugin) Version() string {
	return "1.0.0"
}

func (p *ExamplePlugin) Description() string {
	return "这是一个示例插件，用于演示字符串转换和数值加倍。"
}

func (p *ExamplePlugin) Run(data map[string]interface{}) (map[string]interface{}, error) {
	result := make(map[string]interface{})

	// 演示：处理字符串（转换为大写）
	if msg, ok := data["message"].(string); ok {
		result["echo"] = strings.ToUpper(msg)
	}

	// 演示：处理数值（数值加倍）
	if val, ok := data["value"].(float64); ok {
		result["doubled_value"] = val * 2
	}

	result["status"] = "success"
	result["plugin_info"] = fmt.Sprintf("%s v%s", p.Name(), p.Version())

	return result, nil
}

func main() {
	// 插件需要接受 --port 参数
	port := flag.Int("port", 50051, "The gRPC server port")
	flag.Parse()

	// 使用 SDK 启动插件服务
	plugin := &ExamplePlugin{}
	if err := sdk.Serve(plugin, *port); err != nil {
		log.Fatalf("Failed to serve plugin: %v", err)
	}
}
