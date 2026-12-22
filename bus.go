package meadow

import (
	"context"
	"net/http"

	"github.com/polymath-ai-labs/meadow-go/internal/apigen"
)

// BusService manages project channels and messages. Get it from [Client].
type BusService struct{ c *Client }

// CreateChannel creates a channel (createBusChannel).
func (s *BusService) CreateChannel(ctx context.Context, body CreateBusChannelRequest, opts ...RequestOption) (*BusChannel, error) {
	return callJSON[BusChannel](ctx, s.c, call{opts: opts, build: func(server string) (*http.Request, error) {
		return apigen.NewCreateBusChannelRequest(server, body)
	}})
}

// ListChannels lists project channels (listBusChannels).
func (s *BusService) ListChannels(ctx context.Context, params *ListBusChannelsParams, opts ...RequestOption) ([]BusChannel, error) {
	return callList[BusChannel](ctx, s.c, call{opts: opts, safe: true, build: func(server string) (*http.Request, error) {
		return apigen.NewListBusChannelsRequest(server, params)
	}})
}

// DeleteChannel deletes a project channel and its messages
// (deleteBusChannel).
func (s *BusService) DeleteChannel(ctx context.Context, channel string, opts ...RequestOption) error {
	if err := pathIDs("channel", channel); err != nil {
		return err
	}
	return s.c.doJSON(ctx, call{opts: opts, safe: true, build: func(server string) (*http.Request, error) {
		return apigen.NewDeleteBusChannelRequest(server, channel)
	}}, nil)
}

// PostMessage posts a message to a channel (postBusChannelMessage).
func (s *BusService) PostMessage(ctx context.Context, channel string, body PostBusChannelMessageRequest, params *PostBusChannelMessageParams, opts ...RequestOption) (*BusMessage, error) {
	if err := pathIDs("channel", channel); err != nil {
		return nil, err
	}
	var p PostBusChannelMessageParams
	if params != nil {
		p = *params
	}
	p.IdempotencyKey = s.c.idempotencyKey(p.IdempotencyKey, opts)
	return callJSON[BusMessage](ctx, s.c, call{opts: opts, safe: p.IdempotencyKey != nil, build: func(server string) (*http.Request, error) {
		return apigen.NewPostBusChannelMessageRequest(server, channel, &p, body)
	}})
}

// ListMessages lists messages in a channel (listBusChannelMessages).
func (s *BusService) ListMessages(ctx context.Context, channel string, params *ListBusChannelMessagesParams, opts ...RequestOption) ([]BusMessage, error) {
	if err := pathIDs("channel", channel); err != nil {
		return nil, err
	}
	return callList[BusMessage](ctx, s.c, call{opts: opts, safe: true, build: func(server string) (*http.Request, error) {
		return apigen.NewListBusChannelMessagesRequest(server, channel, params)
	}})
}
