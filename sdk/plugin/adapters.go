// SPDX-License-Identifier: Apache-2.0

package plugin

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"

	"connectrpc.com/connect"
	"github.com/hashicorp/go-hclog"
	goplugin "github.com/hashicorp/go-plugin"
	"google.golang.org/grpc"
	"google.golang.org/grpc/metadata"
	"google.golang.org/protobuf/types/known/structpb"

	sourcev1 "github.com/panelarr/source-api/gen/panelarr/source/v1"
	"github.com/panelarr/source-api/gen/panelarr/source/v1/sourcev1connect"
	"github.com/panelarr/source-api/sdk/internal/instance"
)

// connectServer exposes a Plugin as a Connect handler (standalone mode).
type connectServer struct {
	p   Plugin
	ids instance.Current
}

var _ sourcev1connect.SourcePluginServiceHandler = (*connectServer)(nil)

// checkConnect refuses a call that names an instance this server isn't. Every
// method but GetInfo and Health goes through it (or checkGRPC) before the
// plugin's code.
func (s *connectServer) checkConnect(h http.Header) error {
	if !s.ids.Allows(h.Values(ExpectInstanceHeader)) {
		return ToConnectError(ErrInstanceChanged())
	}
	return nil
}

// checkedConnect is unaryConnect behind checkConnect.
func checkedConnect[Req, Res any](ctx context.Context, s *connectServer, req *connect.Request[Req], f func(context.Context, *Req) (*Res, error)) (*connect.Response[Res], error) {
	if err := s.checkConnect(req.Header()); err != nil {
		return nil, err
	}
	return unaryConnect(ctx, req, f)
}

func unaryConnect[Req, Res any](ctx context.Context, req *connect.Request[Req], f func(context.Context, *Req) (*Res, error)) (*connect.Response[Res], error) {
	res, err := f(ctx, req.Msg)
	if err != nil {
		return nil, ToConnectError(err)
	}
	return connect.NewResponse(res), nil
}

func (s *connectServer) GetInfo(ctx context.Context, r *connect.Request[sourcev1.GetInfoRequest]) (*connect.Response[sourcev1.GetInfoResponse], error) {
	return unaryConnect(ctx, r, s.p.GetInfo)
}

func (s *connectServer) GetConfig(ctx context.Context, r *connect.Request[sourcev1.GetConfigRequest]) (*connect.Response[sourcev1.GetConfigResponse], error) {
	return checkedConnect(ctx, s, r, s.p.GetConfig)
}

func (s *connectServer) SetConfig(ctx context.Context, r *connect.Request[sourcev1.SetConfigRequest]) (*connect.Response[sourcev1.SetConfigResponse], error) {
	return checkedConnect(ctx, s, r, s.p.SetConfig)
}

func (s *connectServer) Health(ctx context.Context, r *connect.Request[sourcev1.HealthRequest]) (*connect.Response[sourcev1.HealthResponse], error) {
	return unaryConnect(ctx, r, func(ctx context.Context, req *sourcev1.HealthRequest) (*sourcev1.HealthResponse, error) {
		return s.ids.Health(ctx, req, InstanceID, s.p.Health)
	})
}

func (s *connectServer) GetNetworkProfile(ctx context.Context, r *connect.Request[sourcev1.GetNetworkProfileRequest]) (*connect.Response[sourcev1.GetNetworkProfileResponse], error) {
	return checkedConnect(ctx, s, r, s.p.GetNetworkProfile)
}

func (s *connectServer) ListSources(ctx context.Context, r *connect.Request[sourcev1.ListSourcesRequest]) (*connect.Response[sourcev1.ListSourcesResponse], error) {
	return checkedConnect(ctx, s, r, s.p.ListSources)
}

func (s *connectServer) GetSource(ctx context.Context, r *connect.Request[sourcev1.GetSourceRequest]) (*connect.Response[sourcev1.GetSourceResponse], error) {
	return checkedConnect(ctx, s, r, s.p.GetSource)
}

func (s *connectServer) GetFilters(ctx context.Context, r *connect.Request[sourcev1.GetFiltersRequest]) (*connect.Response[sourcev1.GetFiltersResponse], error) {
	return checkedConnect(ctx, s, r, s.p.GetFilters)
}

func (s *connectServer) Popular(ctx context.Context, r *connect.Request[sourcev1.PopularRequest]) (*connect.Response[sourcev1.PopularResponse], error) {
	return checkedConnect(ctx, s, r, s.p.Popular)
}

func (s *connectServer) Latest(ctx context.Context, r *connect.Request[sourcev1.LatestRequest]) (*connect.Response[sourcev1.LatestResponse], error) {
	return checkedConnect(ctx, s, r, s.p.Latest)
}

func (s *connectServer) Search(ctx context.Context, r *connect.Request[sourcev1.SearchRequest]) (*connect.Response[sourcev1.SearchResponse], error) {
	return checkedConnect(ctx, s, r, s.p.Search)
}

func (s *connectServer) ResolveUrl(ctx context.Context, r *connect.Request[sourcev1.ResolveUrlRequest]) (*connect.Response[sourcev1.ResolveUrlResponse], error) {
	return checkedConnect(ctx, s, r, s.p.ResolveUrl)
}

func (s *connectServer) GetSeries(ctx context.Context, r *connect.Request[sourcev1.GetSeriesRequest]) (*connect.Response[sourcev1.GetSeriesResponse], error) {
	return checkedConnect(ctx, s, r, s.p.GetSeries)
}

func (s *connectServer) ListChapters(ctx context.Context, r *connect.Request[sourcev1.ListChaptersRequest]) (*connect.Response[sourcev1.ListChaptersResponse], error) {
	return checkedConnect(ctx, s, r, s.p.ListChapters)
}

func (s *connectServer) ListPages(ctx context.Context, r *connect.Request[sourcev1.ListPagesRequest]) (*connect.Response[sourcev1.ListPagesResponse], error) {
	return checkedConnect(ctx, s, r, s.p.ListPages)
}

func (s *connectServer) GetSettingsSchema(ctx context.Context, r *connect.Request[sourcev1.GetSettingsSchemaRequest]) (*connect.Response[sourcev1.GetSettingsSchemaResponse], error) {
	return checkedConnect(ctx, s, r, s.p.GetSettingsSchema)
}

func (s *connectServer) GetSettings(ctx context.Context, r *connect.Request[sourcev1.GetSettingsRequest]) (*connect.Response[sourcev1.GetSettingsResponse], error) {
	return checkedConnect(ctx, s, r, s.p.GetSettings)
}

func (s *connectServer) SetSettings(ctx context.Context, r *connect.Request[sourcev1.SetSettingsRequest]) (*connect.Response[sourcev1.SetSettingsResponse], error) {
	return checkedConnect(ctx, s, r, s.p.SetSettings)
}

func (s *connectServer) SetNetworkProfile(ctx context.Context, r *connect.Request[sourcev1.SetNetworkProfileRequest]) (*connect.Response[sourcev1.SetNetworkProfileResponse], error) {
	return checkedConnect(ctx, s, r, s.p.SetNetworkProfile)
}

func (s *connectServer) ListPackages(ctx context.Context, r *connect.Request[sourcev1.ListPackagesRequest]) (*connect.Response[sourcev1.ListPackagesResponse], error) {
	return checkedConnect(ctx, s, r, s.p.ListPackages)
}

func (s *connectServer) GetPackage(ctx context.Context, r *connect.Request[sourcev1.GetPackageRequest]) (*connect.Response[sourcev1.GetPackageResponse], error) {
	return checkedConnect(ctx, s, r, s.p.GetPackage)
}

func (s *connectServer) InstallPackage(ctx context.Context, r *connect.Request[sourcev1.InstallPackageRequest]) (*connect.Response[sourcev1.InstallPackageResponse], error) {
	return checkedConnect(ctx, s, r, s.p.InstallPackage)
}

func (s *connectServer) UpdatePackage(ctx context.Context, r *connect.Request[sourcev1.UpdatePackageRequest]) (*connect.Response[sourcev1.UpdatePackageResponse], error) {
	return checkedConnect(ctx, s, r, s.p.UpdatePackage)
}

func (s *connectServer) UninstallPackage(ctx context.Context, r *connect.Request[sourcev1.UninstallPackageRequest]) (*connect.Response[sourcev1.UninstallPackageResponse], error) {
	return checkedConnect(ctx, s, r, s.p.UninstallPackage)
}

func (s *connectServer) SetPackageSettings(ctx context.Context, r *connect.Request[sourcev1.SetPackageSettingsRequest]) (*connect.Response[sourcev1.SetPackageSettingsResponse], error) {
	return checkedConnect(ctx, s, r, s.p.SetPackageSettings)
}

func (s *connectServer) ListJobs(ctx context.Context, r *connect.Request[sourcev1.ListJobsRequest]) (*connect.Response[sourcev1.ListJobsResponse], error) {
	return checkedConnect(ctx, s, r, s.p.ListJobs)
}

func (s *connectServer) GetJob(ctx context.Context, r *connect.Request[sourcev1.GetJobRequest]) (*connect.Response[sourcev1.GetJobResponse], error) {
	return checkedConnect(ctx, s, r, s.p.GetJob)
}

func (s *connectServer) ListJobRuns(ctx context.Context, r *connect.Request[sourcev1.ListJobRunsRequest]) (*connect.Response[sourcev1.ListJobRunsResponse], error) {
	return checkedConnect(ctx, s, r, s.p.ListJobRuns)
}

func (s *connectServer) GetJobRun(ctx context.Context, r *connect.Request[sourcev1.GetJobRunRequest]) (*connect.Response[sourcev1.GetJobRunResponse], error) {
	return checkedConnect(ctx, s, r, s.p.GetJobRun)
}

func (s *connectServer) RunJob(ctx context.Context, r *connect.Request[sourcev1.RunJobRequest]) (*connect.Response[sourcev1.RunJobResponse], error) {
	return checkedConnect(ctx, s, r, s.p.RunJob)
}

func (s *connectServer) CancelJobRun(ctx context.Context, r *connect.Request[sourcev1.CancelJobRunRequest]) (*connect.Response[sourcev1.CancelJobRunResponse], error) {
	return checkedConnect(ctx, s, r, s.p.CancelJobRun)
}

func (s *connectServer) ListOrigins(ctx context.Context, r *connect.Request[sourcev1.ListOriginsRequest]) (*connect.Response[sourcev1.ListOriginsResponse], error) {
	return checkedConnect(ctx, s, r, s.p.ListOrigins)
}

func (s *connectServer) RefreshOrigin(ctx context.Context, r *connect.Request[sourcev1.RefreshOriginRequest]) (*connect.Response[sourcev1.RefreshOriginResponse], error) {
	return checkedConnect(ctx, s, r, s.p.RefreshOrigin)
}

func (s *connectServer) ReloadPackage(ctx context.Context, r *connect.Request[sourcev1.ReloadPackageRequest]) (*connect.Response[sourcev1.ReloadPackageResponse], error) {
	return checkedConnect(ctx, s, r, s.p.ReloadPackage)
}

func (s *connectServer) SetSourceHealthCheck(ctx context.Context, r *connect.Request[sourcev1.SetSourceHealthCheckRequest]) (*connect.Response[sourcev1.SetSourceHealthCheckResponse], error) {
	return checkedConnect(ctx, s, r, s.p.SetSourceHealthCheck)
}

func (s *connectServer) FetchImage(ctx context.Context, r *connect.Request[sourcev1.FetchImageRequest], stream *connect.ServerStream[sourcev1.FetchImageResponse]) error {
	if err := s.checkConnect(r.Header()); err != nil {
		return err
	}
	return ToConnectError(s.p.FetchImage(ctx, r.Msg, stream.Send))
}

// grpcServer exposes a Plugin as a gRPC service (managed mode).
type grpcServer struct {
	sourcev1.UnimplementedSourcePluginServiceServer
	p   Plugin
	ids instance.Current
}

func (s *grpcServer) checkGRPC(ctx context.Context) error {
	if !s.ids.Allows(metadata.ValueFromIncomingContext(ctx, ExpectInstanceHeader)) {
		return ToGRPCError(ErrInstanceChanged())
	}
	return nil
}

// checkedGRPC is unaryGRPC behind checkGRPC.
func checkedGRPC[Req, Res any](ctx context.Context, s *grpcServer, req *Req, f func(context.Context, *Req) (*Res, error)) (*Res, error) {
	if err := s.checkGRPC(ctx); err != nil {
		return nil, err
	}
	return unaryGRPC(ctx, req, f)
}

func unaryGRPC[Req, Res any](ctx context.Context, req *Req, f func(context.Context, *Req) (*Res, error)) (*Res, error) {
	res, err := f(ctx, req)
	if err != nil {
		return nil, ToGRPCError(err)
	}
	return res, nil
}

func (s *grpcServer) GetInfo(ctx context.Context, r *sourcev1.GetInfoRequest) (*sourcev1.GetInfoResponse, error) {
	return unaryGRPC(ctx, r, s.p.GetInfo)
}

func (s *grpcServer) GetConfig(ctx context.Context, r *sourcev1.GetConfigRequest) (*sourcev1.GetConfigResponse, error) {
	return checkedGRPC(ctx, s, r, s.p.GetConfig)
}

func (s *grpcServer) SetConfig(ctx context.Context, r *sourcev1.SetConfigRequest) (*sourcev1.SetConfigResponse, error) {
	return checkedGRPC(ctx, s, r, s.p.SetConfig)
}

func (s *grpcServer) Health(ctx context.Context, r *sourcev1.HealthRequest) (*sourcev1.HealthResponse, error) {
	return unaryGRPC(ctx, r, func(ctx context.Context, req *sourcev1.HealthRequest) (*sourcev1.HealthResponse, error) {
		return s.ids.Health(ctx, req, InstanceID, s.p.Health)
	})
}

func (s *grpcServer) GetNetworkProfile(ctx context.Context, r *sourcev1.GetNetworkProfileRequest) (*sourcev1.GetNetworkProfileResponse, error) {
	return checkedGRPC(ctx, s, r, s.p.GetNetworkProfile)
}

func (s *grpcServer) ListSources(ctx context.Context, r *sourcev1.ListSourcesRequest) (*sourcev1.ListSourcesResponse, error) {
	return checkedGRPC(ctx, s, r, s.p.ListSources)
}

func (s *grpcServer) GetSource(ctx context.Context, r *sourcev1.GetSourceRequest) (*sourcev1.GetSourceResponse, error) {
	return checkedGRPC(ctx, s, r, s.p.GetSource)
}

func (s *grpcServer) GetFilters(ctx context.Context, r *sourcev1.GetFiltersRequest) (*sourcev1.GetFiltersResponse, error) {
	return checkedGRPC(ctx, s, r, s.p.GetFilters)
}

func (s *grpcServer) Popular(ctx context.Context, r *sourcev1.PopularRequest) (*sourcev1.PopularResponse, error) {
	return checkedGRPC(ctx, s, r, s.p.Popular)
}

func (s *grpcServer) Latest(ctx context.Context, r *sourcev1.LatestRequest) (*sourcev1.LatestResponse, error) {
	return checkedGRPC(ctx, s, r, s.p.Latest)
}

func (s *grpcServer) Search(ctx context.Context, r *sourcev1.SearchRequest) (*sourcev1.SearchResponse, error) {
	return checkedGRPC(ctx, s, r, s.p.Search)
}

func (s *grpcServer) ResolveUrl(ctx context.Context, r *sourcev1.ResolveUrlRequest) (*sourcev1.ResolveUrlResponse, error) {
	return checkedGRPC(ctx, s, r, s.p.ResolveUrl)
}

func (s *grpcServer) GetSeries(ctx context.Context, r *sourcev1.GetSeriesRequest) (*sourcev1.GetSeriesResponse, error) {
	return checkedGRPC(ctx, s, r, s.p.GetSeries)
}

func (s *grpcServer) ListChapters(ctx context.Context, r *sourcev1.ListChaptersRequest) (*sourcev1.ListChaptersResponse, error) {
	return checkedGRPC(ctx, s, r, s.p.ListChapters)
}

func (s *grpcServer) ListPages(ctx context.Context, r *sourcev1.ListPagesRequest) (*sourcev1.ListPagesResponse, error) {
	return checkedGRPC(ctx, s, r, s.p.ListPages)
}

func (s *grpcServer) GetSettingsSchema(ctx context.Context, r *sourcev1.GetSettingsSchemaRequest) (*sourcev1.GetSettingsSchemaResponse, error) {
	return checkedGRPC(ctx, s, r, s.p.GetSettingsSchema)
}

func (s *grpcServer) GetSettings(ctx context.Context, r *sourcev1.GetSettingsRequest) (*sourcev1.GetSettingsResponse, error) {
	return checkedGRPC(ctx, s, r, s.p.GetSettings)
}

func (s *grpcServer) SetSettings(ctx context.Context, r *sourcev1.SetSettingsRequest) (*sourcev1.SetSettingsResponse, error) {
	return checkedGRPC(ctx, s, r, s.p.SetSettings)
}

func (s *grpcServer) SetNetworkProfile(ctx context.Context, r *sourcev1.SetNetworkProfileRequest) (*sourcev1.SetNetworkProfileResponse, error) {
	return checkedGRPC(ctx, s, r, s.p.SetNetworkProfile)
}

func (s *grpcServer) ListPackages(ctx context.Context, r *sourcev1.ListPackagesRequest) (*sourcev1.ListPackagesResponse, error) {
	return checkedGRPC(ctx, s, r, s.p.ListPackages)
}

func (s *grpcServer) GetPackage(ctx context.Context, r *sourcev1.GetPackageRequest) (*sourcev1.GetPackageResponse, error) {
	return checkedGRPC(ctx, s, r, s.p.GetPackage)
}

func (s *grpcServer) InstallPackage(ctx context.Context, r *sourcev1.InstallPackageRequest) (*sourcev1.InstallPackageResponse, error) {
	return checkedGRPC(ctx, s, r, s.p.InstallPackage)
}

func (s *grpcServer) UpdatePackage(ctx context.Context, r *sourcev1.UpdatePackageRequest) (*sourcev1.UpdatePackageResponse, error) {
	return checkedGRPC(ctx, s, r, s.p.UpdatePackage)
}

func (s *grpcServer) UninstallPackage(ctx context.Context, r *sourcev1.UninstallPackageRequest) (*sourcev1.UninstallPackageResponse, error) {
	return checkedGRPC(ctx, s, r, s.p.UninstallPackage)
}

func (s *grpcServer) SetPackageSettings(ctx context.Context, r *sourcev1.SetPackageSettingsRequest) (*sourcev1.SetPackageSettingsResponse, error) {
	return checkedGRPC(ctx, s, r, s.p.SetPackageSettings)
}

func (s *grpcServer) ListJobs(ctx context.Context, r *sourcev1.ListJobsRequest) (*sourcev1.ListJobsResponse, error) {
	return checkedGRPC(ctx, s, r, s.p.ListJobs)
}

func (s *grpcServer) GetJob(ctx context.Context, r *sourcev1.GetJobRequest) (*sourcev1.GetJobResponse, error) {
	return checkedGRPC(ctx, s, r, s.p.GetJob)
}

func (s *grpcServer) ListJobRuns(ctx context.Context, r *sourcev1.ListJobRunsRequest) (*sourcev1.ListJobRunsResponse, error) {
	return checkedGRPC(ctx, s, r, s.p.ListJobRuns)
}

func (s *grpcServer) GetJobRun(ctx context.Context, r *sourcev1.GetJobRunRequest) (*sourcev1.GetJobRunResponse, error) {
	return checkedGRPC(ctx, s, r, s.p.GetJobRun)
}

func (s *grpcServer) RunJob(ctx context.Context, r *sourcev1.RunJobRequest) (*sourcev1.RunJobResponse, error) {
	return checkedGRPC(ctx, s, r, s.p.RunJob)
}

func (s *grpcServer) CancelJobRun(ctx context.Context, r *sourcev1.CancelJobRunRequest) (*sourcev1.CancelJobRunResponse, error) {
	return checkedGRPC(ctx, s, r, s.p.CancelJobRun)
}

func (s *grpcServer) ListOrigins(ctx context.Context, r *sourcev1.ListOriginsRequest) (*sourcev1.ListOriginsResponse, error) {
	return checkedGRPC(ctx, s, r, s.p.ListOrigins)
}

func (s *grpcServer) RefreshOrigin(ctx context.Context, r *sourcev1.RefreshOriginRequest) (*sourcev1.RefreshOriginResponse, error) {
	return checkedGRPC(ctx, s, r, s.p.RefreshOrigin)
}

func (s *grpcServer) ReloadPackage(ctx context.Context, r *sourcev1.ReloadPackageRequest) (*sourcev1.ReloadPackageResponse, error) {
	return checkedGRPC(ctx, s, r, s.p.ReloadPackage)
}

func (s *grpcServer) SetSourceHealthCheck(ctx context.Context, r *sourcev1.SetSourceHealthCheckRequest) (*sourcev1.SetSourceHealthCheckResponse, error) {
	return checkedGRPC(ctx, s, r, s.p.SetSourceHealthCheck)
}

func (s *grpcServer) FetchImage(r *sourcev1.FetchImageRequest, stream grpc.ServerStreamingServer[sourcev1.FetchImageResponse]) error {
	if err := s.checkGRPC(stream.Context()); err != nil {
		return err
	}
	return ToGRPCError(s.p.FetchImage(stream.Context(), r, stream.Send))
}

// RegisterGRPC registers p on a gRPC server, for hosts and tests that run
// their own grpc-go server.
func RegisterGRPC(s *grpc.Server, p Plugin) {
	sourcev1.RegisterSourcePluginServiceServer(s, &grpcServer{p: p})
}

// GRPCPlugin is the go-plugin glue for source plugins. Hosts use it with a
// nil Impl to dispense a client; plugins serve with Impl set.
type GRPCPlugin struct {
	goplugin.NetRPCUnsupportedPlugin
	Impl Plugin
}

// GRPCServer registers the plugin on the go-plugin gRPC server.
func (g *GRPCPlugin) GRPCServer(_ *goplugin.GRPCBroker, s *grpc.Server) error {
	RegisterGRPC(s, g.Impl)
	return nil
}

// GRPCClient returns a gRPC client for the plugin service.
func (g *GRPCPlugin) GRPCClient(_ context.Context, _ *goplugin.GRPCBroker, c *grpc.ClientConn) (any, error) {
	return sourcev1.NewSourcePluginServiceClient(c), nil
}

// PluginSet is the go-plugin plugin set for source plugins.
func PluginSet(impl Plugin) goplugin.PluginSet {
	return goplugin.PluginSet{PluginName: &GRPCPlugin{Impl: impl}}
}

func serveManaged(p Plugin) {
	goplugin.Serve(&goplugin.ServeConfig{
		HandshakeConfig: Handshake,
		Plugins:         PluginSet(p),
		GRPCServer: func(opts []grpc.ServerOption) *grpc.Server {
			opts = append(opts, grpc.MaxRecvMsgSize(MaxMessageSize), grpc.MaxSendMsgSize(MaxMessageSize))
			return grpc.NewServer(opts...)
		},
		Logger: hclog.New(&hclog.LoggerOptions{Name: "plugin", JSONFormat: true, Level: hclog.Info}),
	})
}

// applyConfigFile sends the configuration in a JSON file to the plugin.
func applyConfigFile(ctx context.Context, p Plugin, path string) error {
	raw, err := os.ReadFile(path) //nolint:gosec // the operator chose the file
	if err != nil {
		return fmt.Errorf("plugin: config: %w", err)
	}
	var values map[string]any
	if err := json.Unmarshal(raw, &values); err != nil {
		return fmt.Errorf("plugin: config %s is not a JSON object: %w", path, err)
	}
	st, err := structpb.NewStruct(values)
	if err != nil {
		return fmt.Errorf("plugin: config: %w", err)
	}
	if _, err := p.SetConfig(ctx, &sourcev1.SetConfigRequest{Values: st}); err != nil {
		return fmt.Errorf("plugin: config %s: %w", path, err)
	}
	return nil
}
