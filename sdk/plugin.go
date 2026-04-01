package sdk

import (
	"context"
	"fmt"
	"net"
	"plugin-system/proto"

	"google.golang.org/grpc"
	"google.golang.org/protobuf/types/known/structpb"
)

// Plugin 是插件必须实现的接口
type Plugin interface {
	// Name 返回插件的名称
	Name() string
	// Version 返回插件的版本
	Version() string
	// Description 返回插件的描述
	Description() string
	// Run 执行插件的核心逻辑
	Run(data map[string]interface{}) (map[string]interface{}, error)
}

// PluginInfo 描述插件的元数据
type PluginInfo struct {
	Name        string `json:"name"`
	Version     string `json:"version"`
	Description string `json:"description"`
}

// pluginServer 是 gRPC 服务的包装器，将 gRPC 请求转发给 Plugin 接口
type pluginServer struct {
	proto.UnimplementedPluginServiceServer
	impl Plugin
}

func (s *pluginServer) GetMetadata(ctx context.Context, req *proto.GetMetadataRequest) (*proto.GetMetadataResponse, error) {
	return &proto.GetMetadataResponse{
		Name:        s.impl.Name(),
		Version:     s.impl.Version(),
		Description: s.impl.Description(),
	}, nil
}

func (s *pluginServer) Execute(ctx context.Context, req *proto.ExecuteRequest) (*proto.ExecuteResponse, error) {
	// 将 protobuf Struct 转换为 map[string]any
	input := req.InputData.AsMap()

	// 调用插件逻辑
	output, err := s.impl.Run(input)
	if err != nil {
		return &proto.ExecuteResponse{Error: err.Error()}, nil
	}

	// 将 map[string]any 转换为 protobuf Struct
	outputStruct, err := structpb.NewStruct(output)
	if err != nil {
		return nil, fmt.Errorf("failed to convert output to struct: %w", err)
	}

	return &proto.ExecuteResponse{
		OutputData: outputStruct,
	}, nil
}

// Serve 启动插件的 gRPC 服务。这是插件 main 函数的入口点。
func Serve(p Plugin, port int) error {
	lis, err := net.Listen("tcp", fmt.Sprintf(":%d", port))
	if err != nil {
		return fmt.Errorf("failed to listen: %w", err)
	}

	s := grpc.NewServer()
	proto.RegisterPluginServiceServer(s, &pluginServer{impl: p})

	fmt.Printf("Plugin %s (%s) starting on port %d...\n", p.Name(), p.Version(), port)
	return s.Serve(lis)
}
