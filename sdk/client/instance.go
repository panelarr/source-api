// SPDX-License-Identifier: Apache-2.0

package client

import (
	"context"

	"connectrpc.com/connect"
	"google.golang.org/grpc/metadata"

	sourcev1 "github.com/panelarr/source-api/gen/panelarr/source/v1"
	"github.com/panelarr/source-api/gen/panelarr/source/v1/sourcev1connect"
	"github.com/panelarr/source-api/sdk/plugin"
)

type expectKey struct{}

// ExpectInstance returns a context whose calls name id, the instance_id of a
// Health answer, as the plugin instance they are meant for. A plugin whose
// latest Health answer gave another ID, such as one restarted since, refuses
// them before doing anything (see [plugin.IsInstanceChanged]). Health and
// GetInfo never name one, and an empty id names none.
//
// All clients of this package honour it.
func ExpectInstance(ctx context.Context, id string) context.Context {
	return context.WithValue(ctx, expectKey{}, id)
}

func expected(ctx context.Context) string {
	id, _ := ctx.Value(expectKey{}).(string)
	return id
}

// expectConnect puts the expected instance on a remote client's calls.
type expectConnect struct{}

func expectHeader(ctx context.Context, procedure string) string {
	switch procedure {
	case sourcev1connect.SourcePluginServiceHealthProcedure, sourcev1connect.SourcePluginServiceGetInfoProcedure:
		return ""
	}
	return expected(ctx)
}

func (expectConnect) WrapUnary(next connect.UnaryFunc) connect.UnaryFunc {
	return func(ctx context.Context, req connect.AnyRequest) (connect.AnyResponse, error) {
		if id := expectHeader(ctx, req.Spec().Procedure); id != "" {
			req.Header().Set(plugin.ExpectInstanceHeader, id)
		}
		return next(ctx, req)
	}
}

func (expectConnect) WrapStreamingClient(next connect.StreamingClientFunc) connect.StreamingClientFunc {
	return func(ctx context.Context, spec connect.Spec) connect.StreamingClientConn {
		conn := next(ctx, spec)
		if id := expectHeader(ctx, spec.Procedure); id != "" {
			conn.RequestHeader().Set(plugin.ExpectInstanceHeader, id)
		}
		return conn
	}
}

func (expectConnect) WrapStreamingHandler(next connect.StreamingHandlerFunc) connect.StreamingHandlerFunc {
	return next
}

// expectOutgoing is expectConnect for a gRPC connection: it returns the
// context to send req with.
func expectOutgoing(ctx context.Context, req any) context.Context {
	switch req.(type) {
	case *sourcev1.HealthRequest, *sourcev1.GetInfoRequest:
		return ctx
	}
	id := expected(ctx)
	if id == "" {
		return ctx
	}
	md, _ := metadata.FromOutgoingContext(ctx)
	md = md.Copy()
	md.Set(plugin.ExpectInstanceHeader, id)
	return metadata.NewOutgoingContext(ctx, md)
}
