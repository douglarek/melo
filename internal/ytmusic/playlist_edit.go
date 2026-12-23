package ytmusic

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
)

// AddToPlaylist adds a video to a playlist of the signed-in account. The
// playlist may be named with the VL browse prefix the library uses.
func (c *Client) AddToPlaylist(ctx context.Context, playlistID, videoID string) error {
	playlistID = strings.TrimPrefix(playlistID, "VL")
	if playlistID == "" || videoID == "" {
		return fmt.Errorf("playlist and video are required")
	}
	data, err := c.post(ctx, "browse/edit_playlist", map[string]any{
		"playlistId": playlistID,
		"actions": []any{map[string]any{
			"action":       "ACTION_ADD_VIDEO",
			"addedVideoId": videoID,
		}},
	}, nil)
	if err != nil {
		return err
	}
	var result struct {
		Status string `json:"status"`
	}
	if err := json.Unmarshal(data, &result); err != nil {
		return fmt.Errorf("playlist edit response: %w", err)
	}
	if result.Status != "STATUS_SUCCEEDED" {
		return fmt.Errorf("playlist edit: %s", playlistWriteFailure(data, result.Status))
	}
	return nil
}

// RemoveFromPlaylist removes a video from a playlist of the signed-in
// account. setVideoID names the particular entry when the playlist holds the
// same video more than once; an empty one falls back to the video's ID.
func (c *Client) RemoveFromPlaylist(ctx context.Context, playlistID, videoID, setVideoID string) error {
	playlistID = strings.TrimPrefix(playlistID, "VL")
	if playlistID == "" || videoID == "" {
		return fmt.Errorf("playlist and video are required")
	}
	action := map[string]any{
		"action":         "ACTION_REMOVE_VIDEO",
		"removedVideoId": videoID,
		"setVideoId":     setVideoID,
	}
	if setVideoID == "" {
		action["action"] = "ACTION_REMOVE_VIDEO_BY_VIDEO_ID"
		delete(action, "setVideoId")
	}
	data, err := c.post(ctx, "browse/edit_playlist", map[string]any{
		"playlistId": playlistID,
		"actions":    []any{action},
	}, nil)
	if err != nil {
		return err
	}
	var result struct {
		Status string `json:"status"`
	}
	if err := json.Unmarshal(data, &result); err != nil {
		return fmt.Errorf("playlist edit response: %w", err)
	}
	if result.Status != "STATUS_SUCCEEDED" {
		return fmt.Errorf("playlist edit: %s", playlistWriteFailure(data, result.Status))
	}
	return nil
}

// CreatePlaylist creates a private playlist of the signed-in account. Any
// videoIDs are put in it as it is made, saving a second edit request.
func (c *Client) CreatePlaylist(ctx context.Context, title string, videoIDs ...string) (string, error) {
	title = strings.TrimSpace(title)
	if title == "" {
		return "", fmt.Errorf("playlist title is empty")
	}
	body := map[string]any{
		"title":         title,
		"description":   "",
		"privacyStatus": "PRIVATE",
	}
	if len(videoIDs) > 0 {
		body["videoIds"] = videoIDs
	}
	data, err := c.post(ctx, "playlist/create", body, nil)
	if err != nil {
		return "", err
	}
	var result struct {
		PlaylistID string `json:"playlistId"`
		Status     string `json:"status"`
	}
	if err := json.Unmarshal(data, &result); err != nil {
		return "", fmt.Errorf("playlist create response: %w", err)
	}
	if result.PlaylistID == "" {
		return "", fmt.Errorf("playlist create: %s", playlistWriteFailure(data, result.Status))
	}
	return result.PlaylistID, nil
}

func playlistWriteFailure(data []byte, status string) string {
	var response struct {
		Error struct {
			Message string `json:"message"`
		} `json:"error"`
	}
	_ = json.Unmarshal(data, &response)
	if response.Error.Message != "" {
		return response.Error.Message
	}
	if status != "" {
		return status
	}
	return "the request was not performed"
}
