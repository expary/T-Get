package telegram

import (
	"bufio"
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	gotdcrypto "github.com/gotd/td/crypto"
	"github.com/gotd/td/telegram/downloader"
	messagepeer "github.com/gotd/td/telegram/message/peer"
	"github.com/gotd/td/telegram/peers"
	"github.com/gotd/td/telegram/query"
	"github.com/gotd/td/telegram/query/messages"
	"github.com/gotd/td/tg"
	"github.com/gotd/td/tgerr"
)

var (
	ErrPeerNotFound     = errors.New("Telegram chat was not found in this account")
	ErrMessageNotFound  = errors.New("Telegram message was not found")
	ErrFileNotFound     = errors.New("Telegram message does not contain a file")
	ErrProtectedContent = errors.New("Telegram message content is protected")
	ErrForwardForbidden = errors.New("Telegram destination does not allow forwarding")
)

const maxGroupedMediaMessages = 10

type Progress struct {
	Completed       int64
	Total           int64
	BytesDownloaded int64
}

type ProgressFunc func(Progress) error
type LogFunc func(level, message string) error

type downloadItem struct {
	messageID int
	file      messages.File
	size      int64
	prefix    string
}

func (m *Manager) DownloadFiles(
	ctx context.Context,
	taskID int64,
	sourceURL string,
	downloadDir string,
	downloadSpeedLimit int64,
	detectGroupedMedia bool,
	progress ProgressFunc,
	log LogFunc,
) (string, error) {
	link, err := ParseLink(sourceURL)
	if err != nil || !link.HasMessage() {
		return "", ErrInvalidLink
	}
	api, peerManager, err := m.client()
	if err != nil {
		return "", err
	}
	inputPeer, err := resolveInputPeer(ctx, api, peerManager, link)
	if err != nil {
		return "", err
	}
	message, err := getMessage(ctx, api, inputPeer, link.MessageID)
	if err != nil {
		return "", err
	}
	downloadMessages := []*tg.Message{message}
	if detectGroupedMedia {
		if _, ok := message.GetGroupedID(); ok {
			candidates, err := getNearbyMessages(ctx, api, inputPeer, message.ID)
			if err != nil {
				return "", err
			}
			downloadMessages = selectGroupedMessages(message, candidates)
		}
	}

	items, err := linkedFileItems(downloadMessages, inputPeer)
	if err != nil {
		return "", err
	}
	if len(items) == 0 {
		return "", ErrFileNotFound
	}

	directory := filepath.Join(filepath.Clean(downloadDir), "files")
	if err := os.MkdirAll(directory, 0o700); err != nil {
		return "", fmt.Errorf("create file directory: %w", err)
	}
	targetDirectory := directory
	groupDownload := len(items) > 1
	groupCommitted := false
	var groupOutputPath string
	if groupDownload {
		groupID, _ := message.GetGroupedID()
		groupName := fmt.Sprintf("%s_task_%d_album_%d", linkName(link), taskID, groupID)
		targetDirectory, err = os.MkdirTemp(directory, "."+groupName+"_*.part")
		if err != nil {
			return "", fmt.Errorf("create file group directory: %w", err)
		}
		groupOutputPath = filepath.Join(directory, groupName)
		defer func() {
			if !groupCommitted {
				os.RemoveAll(targetDirectory)
			}
		}()
	}

	totalBytes := knownTotalSize(items)
	if err := writeLog(log, "info", fmt.Sprintf("开始下载 Telegram 文件，共 %d 个", len(items))); err != nil {
		return "", err
	}

	var downloadedBytes int64
	var outputPath string
	for index, item := range items {
		filename := fmt.Sprintf("%s_task_%d_%d_%s", linkName(link), taskID, item.messageID, safeFilename(item.file.Name))
		finalPath := filepath.Join(targetDirectory, filename)
		if !groupDownload {
			finalPath, err = availablePath(finalPath)
			if err != nil {
				return "", err
			}
		}
		if err := writeLog(log, "info", fmt.Sprintf("正在下载 %d/%d：%s", index+1, len(items), safeFilename(item.file.Name))); err != nil {
			return "", err
		}
		written, err := downloadFile(ctx, api, item, finalPath, downloadSpeedLimit, downloadedBytes, totalBytes, progress)
		if err != nil {
			return "", err
		}
		downloadedBytes += written
		outputPath = finalPath
	}
	if groupDownload {
		groupOutputPath, err = availablePath(groupOutputPath)
		if err != nil {
			return "", err
		}
		if err := os.Rename(targetDirectory, groupOutputPath); err != nil {
			return "", fmt.Errorf("commit file group directory: %w", err)
		}
		outputPath = groupOutputPath
		groupCommitted = true
	}
	if err := writeProgress(progress, Progress{Completed: downloadedBytes, Total: totalBytes, BytesDownloaded: downloadedBytes}); err != nil {
		return "", err
	}
	if err := writeLog(log, "info", fmt.Sprintf("Telegram 文件下载完成，共 %d 个", len(items))); err != nil {
		return "", err
	}
	return outputPath, nil
}

func (m *Manager) ForwardFiles(
	ctx context.Context,
	sourceURL string,
	targetURL string,
	detectGroupedMedia bool,
	silent bool,
	dropAuthor bool,
	dropMediaCaptions bool,
	progress ProgressFunc,
	log LogFunc,
) (string, error) {
	sourceLink, err := ParseLink(sourceURL)
	if err != nil || !sourceLink.HasMessage() {
		return "", ErrInvalidLink
	}
	targetLink, err := ParseTarget(targetURL)
	if err != nil {
		return "", ErrInvalidLink
	}
	api, peerManager, err := m.client()
	if err != nil {
		return "", err
	}
	sourcePeer, err := resolveInputPeer(ctx, api, peerManager, sourceLink)
	if err != nil {
		return "", err
	}
	targetPeer, err := resolveInputPeer(ctx, api, peerManager, targetLink)
	if err != nil {
		return "", err
	}

	selected, err := getMessage(ctx, api, sourcePeer, sourceLink.MessageID)
	if err != nil {
		return "", err
	}
	forwardMessages := []*tg.Message{selected}
	if detectGroupedMedia {
		if _, ok := selected.GetGroupedID(); ok {
			nearby, err := getNearbyMessages(ctx, api, sourcePeer, selected.ID)
			if err != nil {
				return "", err
			}
			forwardMessages = selectGroupedMessages(selected, nearby)
		}
	}

	items, err := linkedFileItems(forwardMessages, sourcePeer)
	if err != nil {
		return "", err
	}
	ids := make([]int, len(items))
	for index, item := range items {
		ids[index] = item.messageID
	}
	if len(ids) == 0 {
		return "", ErrFileNotFound
	}
	if err := writeLog(log, "info", fmt.Sprintf("已找到 %d 个待转发文件", len(ids))); err != nil {
		return "", err
	}
	randomIDs := make([]int64, len(ids))
	for index := range randomIDs {
		randomIDs[index], err = gotdcrypto.RandInt64(rand.Reader)
		if err != nil {
			return "", fmt.Errorf("generate Telegram forward ID: %w", err)
		}
	}
	if err := writeLog(log, "info", fmt.Sprintf("正在转发到 %s", targetURL)); err != nil {
		return "", err
	}
	if _, err := api.MessagesForwardMessages(ctx, &tg.MessagesForwardMessagesRequest{
		Silent:            silent,
		DropAuthor:        dropAuthor,
		DropMediaCaptions: dropMediaCaptions,
		FromPeer:          sourcePeer,
		ID:                ids,
		RandomID:          randomIDs,
		ToPeer:            targetPeer,
	}); err != nil {
		if tgerr.Is(err, "CHAT_FORWARDS_RESTRICTED") {
			return "", ErrProtectedContent
		}
		if tgerr.Is(err,
			"CHANNEL_PRIVATE",
			"CHAT_ADMIN_REQUIRED",
			"CHAT_GUEST_SEND_FORBIDDEN",
			"CHAT_RESTRICTED",
			"CHAT_SEND_AUDIOS_FORBIDDEN",
			"CHAT_SEND_DOCS_FORBIDDEN",
			"CHAT_SEND_GIFS_FORBIDDEN",
			"CHAT_SEND_MEDIA_FORBIDDEN",
			"CHAT_SEND_PHOTOS_FORBIDDEN",
			"CHAT_SEND_PLAIN_FORBIDDEN",
			"CHAT_SEND_VIDEOS_FORBIDDEN",
			"CHAT_SEND_VOICES_FORBIDDEN",
			"CHAT_WRITE_FORBIDDEN",
			"SLOWMODE_MULTI_MSGS_DISABLED",
			"USER_BANNED_IN_CHANNEL",
			"USER_IS_BLOCKED",
			"VOICE_MESSAGES_FORBIDDEN",
			"YOU_BLOCKED_USER",
		) {
			return "", ErrForwardForbidden
		}
		return "", fmt.Errorf("forward Telegram files: %w", err)
	}
	if err := writeProgress(progress, Progress{Completed: int64(len(ids)), Total: int64(len(ids))}); err != nil {
		return "", err
	}
	if err := writeLog(log, "info", fmt.Sprintf("Telegram 文件转发完成，共 %d 个", len(ids))); err != nil {
		return "", err
	}
	return "", nil
}

func (m *Manager) DownloadRange(
	ctx context.Context,
	taskID int64,
	sourceURL string,
	downloadDir string,
	downloadSpeedLimit int64,
	rangeType string,
	rangeStart, rangeEnd int64,
	includeDiscussion bool,
	progress ProgressFunc,
	log LogFunc,
) (string, error) {
	link, err := ParseLink(sourceURL)
	if err != nil || link.HasMessage() {
		return "", ErrInvalidLink
	}
	selector, err := newRangeSelector(rangeType, rangeStart, rangeEnd)
	if err != nil {
		return "", ErrInvalidLink
	}
	api, peerManager, err := m.client()
	if err != nil {
		return "", err
	}
	inputPeer, err := resolveInputPeer(ctx, api, peerManager, link)
	if err != nil {
		return "", err
	}
	resolved, err := peerManager.FromInputPeer(ctx, inputPeer)
	if err != nil {
		return "", fmt.Errorf("resolve Telegram chat: %w", err)
	}
	channel, isChannel := resolved.(peers.Channel)
	if _, isChat := resolved.(peers.Chat); !isChat && !isChannel {
		return "", ErrPeerNotFound
	}
	if includeDiscussion && (!isChannel || !channel.IsBroadcast()) {
		includeDiscussion = false
		if err := writeLog(log, "warn", "目标不是频道，已忽略讨论区选项"); err != nil {
			return "", err
		}
	}
	items, err := collectRangeItems(ctx, api, inputPeer, selector, includeDiscussion, log)
	if err != nil {
		return "", err
	}
	if len(items) == 0 {
		return "", ErrFileNotFound
	}

	directory := filepath.Join(filepath.Clean(downloadDir), "files")
	if err := os.MkdirAll(directory, 0o700); err != nil {
		return "", fmt.Errorf("create range download directory: %w", err)
	}
	name := fmt.Sprintf("%s_task_%d_%s_%d_%d", linkName(link), taskID, rangeType, rangeStart, rangeEnd)
	finalPath, err := availablePath(filepath.Join(directory, name))
	if err != nil {
		return "", err
	}
	temporaryPath, err := os.MkdirTemp(directory, "."+name+"_*.part")
	if err != nil {
		return "", fmt.Errorf("create range download directory: %w", err)
	}
	committed := false
	defer func() {
		if !committed {
			os.RemoveAll(temporaryPath)
		}
	}()

	if err := writeLog(log, "info", fmt.Sprintf("开始下载范围内文件，共 %d 个", len(items))); err != nil {
		return "", err
	}
	var downloadedBytes int64
	for index, item := range items {
		filename := fmt.Sprintf("%s_%d_%s", item.prefix, item.messageID, safeFilename(item.file.Name))
		path, err := availablePath(filepath.Join(temporaryPath, filename))
		if err != nil {
			return "", err
		}
		if err := writeLog(log, "info", fmt.Sprintf("正在下载 %d/%d：%s", index+1, len(items), safeFilename(item.file.Name))); err != nil {
			return "", err
		}
		written, err := downloadRangeFile(ctx, api, item, path, downloadSpeedLimit, int64(index), int64(len(items)), downloadedBytes, progress)
		if err != nil {
			return "", err
		}
		downloadedBytes += written
		if err := writeProgress(progress, Progress{Completed: int64(index + 1), Total: int64(len(items)), BytesDownloaded: downloadedBytes}); err != nil {
			return "", err
		}
	}
	if err := os.Rename(temporaryPath, finalPath); err != nil {
		return "", fmt.Errorf("commit range download directory: %w", err)
	}
	if err := writeLog(log, "info", fmt.Sprintf("范围文件下载完成，共 %d 个", len(items))); err != nil {
		os.RemoveAll(finalPath)
		return "", err
	}
	committed = true
	return finalPath, nil
}

type rangeSelector struct {
	kind       string
	start, end int64
}

func newRangeSelector(kind string, start, end int64) (rangeSelector, error) {
	if start < 1 || end < start || end > math.MaxInt32 || kind != "time" && kind != "message_id" {
		return rangeSelector{}, ErrInvalidLink
	}
	return rangeSelector{kind: kind, start: start, end: end}, nil
}

func (r rangeSelector) match(message *tg.Message) (selected, done bool) {
	value := int64(message.ID)
	if r.kind == "time" {
		value = int64(message.Date)
	}
	return value >= r.start && value <= r.end, value < r.start
}

func collectRangeItems(
	ctx context.Context,
	api *tg.Client,
	peer tg.InputPeerClass,
	selector rangeSelector,
	includeDiscussion bool,
	log LogFunc,
) ([]downloadItem, error) {
	history := query.Messages(api).GetHistory(peer).BatchSize(100)
	if selector.end < math.MaxInt32 {
		if selector.kind == "time" {
			history.OffsetDate(int(selector.end + 1))
		} else {
			history.OffsetID(int(selector.end + 1))
		}
	}
	iterator := history.Iter()
	items := make([]downloadItem, 0)
	seen := make(map[string]struct{})
	discussionFound := false
	for iterator.Next(ctx) {
		message, ok := iterator.Value().Msg.(*tg.Message)
		if !ok {
			continue
		}
		selected, done := selector.match(message)
		if done {
			break
		}
		if !selected {
			continue
		}
		if item, key, ok := messageDownloadItem(iterator.Value(), "message"); ok {
			if message.Noforwards {
				return nil, ErrProtectedContent
			}
			if _, exists := seen[key]; !exists {
				seen[key] = struct{}{}
				items = append(items, item)
			}
		}
		if includeDiscussion {
			found, err := appendDiscussionItems(ctx, api, peer, message, &items, seen, log)
			if err != nil {
				return nil, err
			}
			discussionFound = discussionFound || found
		}
	}
	if err := iterator.Err(); err != nil {
		return nil, fmt.Errorf("read Telegram message range: %w", err)
	}
	if includeDiscussion && !discussionFound {
		if err := writeLog(log, "warn", "指定范围内没有可读取的讨论区回复"); err != nil {
			return nil, err
		}
	}
	return items, nil
}

func appendDiscussionItems(
	ctx context.Context,
	api *tg.Client,
	channelPeer tg.InputPeerClass,
	post *tg.Message,
	items *[]downloadItem,
	seen map[string]struct{},
	log LogFunc,
) (bool, error) {
	replies, ok := post.GetReplies()
	discussionID, hasDiscussion := replies.GetChannelID()
	if !ok || !replies.GetComments() || replies.GetReplies() == 0 || !hasDiscussion {
		return false, nil
	}
	discussion, err := api.MessagesGetDiscussionMessage(ctx, &tg.MessagesGetDiscussionMessageRequest{Peer: channelPeer, MsgID: post.ID})
	if err != nil {
		if tgerr.Is(err, "MSG_ID_INVALID", "TOPIC_ID_INVALID") {
			return true, writeLog(log, "warn", fmt.Sprintf("消息 %d 没有可读取的讨论线程，已跳过", post.ID))
		}
		return true, fmt.Errorf("read Telegram discussion: %w", err)
	}
	entities := messagepeer.EntitiesFromResult(discussion)
	if len(discussion.Messages) == 0 {
		return true, writeLog(log, "warn", fmt.Sprintf("消息 %d 的讨论线程不可用，已跳过", post.ID))
	}
	root, ok := discussion.Messages[len(discussion.Messages)-1].(*tg.Message)
	if !ok {
		return true, writeLog(log, "warn", fmt.Sprintf("消息 %d 的讨论线程不可用，已跳过", post.ID))
	}
	rootPeer, ok := root.PeerID.(*tg.PeerChannel)
	if !ok || rootPeer.ChannelID != discussionID {
		return true, writeLog(log, "warn", fmt.Sprintf("消息 %d 的讨论线程不可用，已跳过", post.ID))
	}
	discussionPeer, err := entities.ExtractPeer(root.PeerID)
	if err != nil {
		return true, fmt.Errorf("resolve Telegram discussion peer: %w", err)
	}
	rootID := root.ID

	iterator := query.Messages(api).GetReplies(discussionPeer).MsgID(rootID).BatchSize(100).Iter()
	for iterator.Next(ctx) {
		element := iterator.Value()
		message, ok := element.Msg.(*tg.Message)
		if !ok || message.ID == rootID {
			continue
		}
		item, key, ok := messageDownloadItem(element, fmt.Sprintf("discussion_%d", post.ID))
		if !ok {
			continue
		}
		if message.Noforwards {
			if err := writeLog(log, "warn", fmt.Sprintf("讨论区消息 %d 已启用内容保护，已跳过", message.ID)); err != nil {
				return true, err
			}
			continue
		}
		if _, exists := seen[key]; !exists {
			seen[key] = struct{}{}
			*items = append(*items, item)
		}
	}
	if err := iterator.Err(); err != nil {
		if tgerr.Is(err, "MSG_ID_INVALID", "TOPIC_ID_INVALID") {
			return true, writeLog(log, "warn", fmt.Sprintf("消息 %d 的讨论线程已失效，已跳过", post.ID))
		}
		return true, fmt.Errorf("read Telegram discussion replies: %w", err)
	}
	return true, nil
}

func messageDownloadItem(element messages.Elem, prefix string) (downloadItem, string, bool) {
	message, ok := element.Msg.(*tg.Message)
	if !ok {
		return downloadItem{}, "", false
	}
	file, ok := element.File()
	if !ok {
		return downloadItem{}, "", false
	}
	size := int64(0)
	if document, ok := element.Document(); ok {
		size = document.Size
	}
	key := prefix + ":" + strconv.Itoa(message.ID) + ":" + file.Name
	switch location := file.Location.(type) {
	case *tg.InputDocumentFileLocation:
		key = "document:" + strconv.FormatInt(location.ID, 10)
	case *tg.InputPhotoFileLocation:
		key = "photo:" + strconv.FormatInt(location.ID, 10)
	}
	return downloadItem{messageID: message.ID, file: file, size: size, prefix: prefix}, key, true
}

func linkedFileItems(source []*tg.Message, peer tg.InputPeerClass) ([]downloadItem, error) {
	items := make([]downloadItem, 0, len(source))
	for _, message := range source {
		item, _, ok := messageDownloadItem(messages.Elem{Msg: message, Peer: peer}, "")
		if !ok {
			continue
		}
		if message.Noforwards {
			return nil, ErrProtectedContent
		}
		items = append(items, item)
	}
	return items, nil
}

func knownTotalSize(items []downloadItem) int64 {
	var total int64
	for _, item := range items {
		if item.size < 1 {
			return 0
		}
		total += item.size
	}
	return total
}

func downloadRangeFile(
	ctx context.Context,
	api *tg.Client,
	item downloadItem,
	path string,
	downloadSpeedLimit, completed, total, previousBytes int64,
	progress ProgressFunc,
) (int64, error) {
	output, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return 0, fmt.Errorf("create range file: %w", err)
	}
	defer output.Close()
	writer := &progressWriter{writer: output, callback: func(downloaded int64) error {
		return writeProgress(progress, Progress{Completed: completed, Total: total, BytesDownloaded: previousBytes + downloaded})
	}}
	if _, err := downloader.NewDownloader().Download(api, item.file.Location).Stream(ctx, limitDownloadWriter(ctx, writer, downloadSpeedLimit)); err != nil {
		return writer.written, fmt.Errorf("download Telegram file: %w", err)
	}
	if err := output.Sync(); err != nil {
		return writer.written, fmt.Errorf("sync range file: %w", err)
	}
	if err := output.Close(); err != nil {
		return writer.written, fmt.Errorf("close range file: %w", err)
	}
	return writer.written, nil
}

func downloadFile(
	ctx context.Context,
	api *tg.Client,
	item downloadItem,
	finalPath string,
	downloadSpeedLimit int64,
	previousBytes int64,
	totalBytes int64,
	progress ProgressFunc,
) (int64, error) {
	partPath := finalPath + ".part"
	output, err := os.OpenFile(partPath, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o600)
	if err != nil {
		return 0, fmt.Errorf("create file: %w", err)
	}
	committed := false
	defer func() {
		output.Close()
		if !committed {
			os.Remove(partPath)
		}
	}()

	writer := &progressWriter{
		writer: output,
		total:  item.size,
		callback: func(downloaded int64) error {
			current := previousBytes + downloaded
			return writeProgress(progress, Progress{Completed: current, Total: totalBytes, BytesDownloaded: current})
		},
	}
	if _, err := downloader.NewDownloader().Download(api, item.file.Location).Stream(ctx, limitDownloadWriter(ctx, writer, downloadSpeedLimit)); err != nil {
		return writer.written, fmt.Errorf("download Telegram file: %w", err)
	}
	if err := output.Sync(); err != nil {
		return writer.written, fmt.Errorf("sync file: %w", err)
	}
	if err := output.Close(); err != nil {
		return writer.written, fmt.Errorf("close file: %w", err)
	}
	if err := replaceFile(partPath, finalPath); err != nil {
		return writer.written, err
	}
	committed = true
	return writer.written, nil
}

func (m *Manager) ExportChat(
	ctx context.Context,
	sourceURL string,
	downloadDir string,
	progress ProgressFunc,
	log LogFunc,
) (string, error) {
	link, err := ParseLink(sourceURL)
	if err != nil {
		return "", ErrInvalidLink
	}
	api, peerManager, err := m.client()
	if err != nil {
		return "", err
	}
	inputPeer, err := resolveInputPeer(ctx, api, peerManager, link)
	if err != nil {
		return "", err
	}

	directory := filepath.Join(filepath.Clean(downloadDir), "exports")
	if err := os.MkdirAll(directory, 0o700); err != nil {
		return "", fmt.Errorf("create export directory: %w", err)
	}
	filename := fmt.Sprintf("%s_%s.json", linkName(link), time.Now().UTC().Format("20060102_150405"))
	finalPath, err := availablePath(filepath.Join(directory, filename))
	if err != nil {
		return "", err
	}
	partPath := finalPath + ".part"
	output, err := os.OpenFile(partPath, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o600)
	if err != nil {
		return "", fmt.Errorf("create chat export: %w", err)
	}
	committed := false
	defer func() {
		output.Close()
		if !committed {
			os.Remove(partPath)
		}
	}()

	total, countErr := query.Messages(api).GetHistory(inputPeer).BatchSize(100).Count(ctx)
	if countErr != nil {
		if err := writeLog(log, "warn", "无法预取聊天消息总数，将继续导出"); err != nil {
			return "", err
		}
		total = 0
	}
	if err := writeLog(log, "info", "开始导出 Telegram 聊天记录"); err != nil {
		return "", err
	}
	counted := &countingWriter{writer: output}
	buffered := bufio.NewWriterSize(counted, 64*1024)
	if err := writeExportHeader(buffered, sourceURL); err != nil {
		return "", err
	}

	iterator := query.Messages(api).GetHistory(inputPeer).BatchSize(100).Iter()
	var exported int64
	var lastProgress time.Time
	first := true
	for iterator.Next(ctx) {
		message, ok := iterator.Value().Msg.(*tg.Message)
		if !ok {
			continue
		}
		record := toExportMessage(message, inputPeer)
		encoded, err := json.Marshal(record)
		if err != nil {
			return "", fmt.Errorf("encode exported message: %w", err)
		}
		if !first {
			if _, err := io.WriteString(buffered, ",\n"); err != nil {
				return "", fmt.Errorf("write chat export: %w", err)
			}
		}
		first = false
		if _, err := buffered.Write(encoded); err != nil {
			return "", fmt.Errorf("write chat export: %w", err)
		}
		exported++
		now := time.Now()
		if lastProgress.IsZero() || now.Sub(lastProgress) >= 250*time.Millisecond {
			if err := writeProgress(progress, Progress{
				Completed:       exported,
				Total:           int64(total),
				BytesDownloaded: counted.written + int64(buffered.Buffered()),
			}); err != nil {
				return "", err
			}
			lastProgress = now
		}
	}
	if err := iterator.Err(); err != nil {
		return "", fmt.Errorf("read Telegram chat history: %w", err)
	}
	if _, err := io.WriteString(buffered, "\n]}\n"); err != nil {
		return "", fmt.Errorf("finish chat export: %w", err)
	}
	if err := buffered.Flush(); err != nil {
		return "", fmt.Errorf("flush chat export: %w", err)
	}
	if err := output.Sync(); err != nil {
		return "", fmt.Errorf("sync chat export: %w", err)
	}
	if err := output.Close(); err != nil {
		return "", fmt.Errorf("close chat export: %w", err)
	}
	if err := replaceFile(partPath, finalPath); err != nil {
		return "", err
	}
	committed = true
	if err := writeProgress(progress, Progress{Completed: exported, Total: exported, BytesDownloaded: counted.written}); err != nil {
		return "", err
	}
	if err := writeLog(log, "info", fmt.Sprintf("聊天记录导出完成，共 %d 条消息", exported)); err != nil {
		return "", err
	}
	return finalPath, nil
}

func resolveInputPeer(ctx context.Context, api *tg.Client, manager *peers.Manager, link Link) (tg.InputPeerClass, error) {
	if link.Username != "" {
		resolved, err := manager.ResolveDomain(ctx, link.Username)
		if err != nil {
			return nil, fmt.Errorf("%w: %v", ErrPeerNotFound, err)
		}
		return resolved.InputPeer(), nil
	}

	iterator := query.GetDialogs(api).BatchSize(100).Iter()
	for iterator.Next(ctx) {
		input, ok := iterator.Value().Peer.(*tg.InputPeerChannel)
		if ok && input.ChannelID == link.ChannelID {
			return input, nil
		}
	}
	if err := iterator.Err(); err != nil {
		return nil, fmt.Errorf("list Telegram dialogs: %w", err)
	}
	return nil, ErrPeerNotFound
}

func getMessage(ctx context.Context, api *tg.Client, peer tg.InputPeerClass, messageID int) (*tg.Message, error) {
	messages, err := getMessages(ctx, api, peer, []int{messageID})
	if err != nil {
		return nil, err
	}
	for _, message := range messages {
		if message.ID == messageID {
			return message, nil
		}
	}
	return nil, ErrMessageNotFound
}

func getMessages(ctx context.Context, api *tg.Client, peer tg.InputPeerClass, messageIDs []int) ([]*tg.Message, error) {
	ids := make([]tg.InputMessageClass, 0, len(messageIDs))
	for _, messageID := range messageIDs {
		ids = append(ids, &tg.InputMessageID{ID: messageID})
	}
	var result tg.MessagesMessagesClass
	var err error
	if channel, ok := messagepeer.ToInputChannel(peer); ok {
		result, err = api.ChannelsGetMessages(ctx, &tg.ChannelsGetMessagesRequest{Channel: channel, ID: ids})
	} else {
		result, err = api.MessagesGetMessages(ctx, ids)
	}
	if err != nil {
		return nil, fmt.Errorf("get Telegram message: %w", err)
	}
	modified, ok := result.AsModified()
	if !ok {
		return nil, ErrMessageNotFound
	}
	messages := make([]*tg.Message, 0, len(modified.GetMessages()))
	for _, raw := range modified.GetMessages() {
		message, ok := raw.(*tg.Message)
		if ok {
			messages = append(messages, message)
		}
	}
	return messages, nil
}

func getNearbyMessages(ctx context.Context, api *tg.Client, peer tg.InputPeerClass, messageID int) ([]*tg.Message, error) {
	result, err := api.MessagesGetHistory(ctx, &tg.MessagesGetHistoryRequest{
		Peer:      peer,
		OffsetID:  messageID,
		AddOffset: -maxGroupedMediaMessages,
		Limit:     maxGroupedMediaMessages * 2,
	})
	if err != nil {
		return nil, fmt.Errorf("get Telegram media group: %w", err)
	}
	modified, ok := result.AsModified()
	if !ok {
		return nil, ErrMessageNotFound
	}
	messages := make([]*tg.Message, 0, len(modified.GetMessages()))
	for _, raw := range modified.GetMessages() {
		if message, ok := raw.(*tg.Message); ok {
			messages = append(messages, message)
		}
	}
	return messages, nil
}

func selectGroupedMessages(selected *tg.Message, candidates []*tg.Message) []*tg.Message {
	groupID, ok := selected.GetGroupedID()
	if !ok {
		return []*tg.Message{selected}
	}
	grouped := map[int]*tg.Message{selected.ID: selected}
	for _, candidate := range candidates {
		if candidateGroupID, ok := candidate.GetGroupedID(); ok && candidateGroupID == groupID {
			grouped[candidate.ID] = candidate
		}
	}
	result := make([]*tg.Message, 0, len(grouped))
	for _, message := range grouped {
		result = append(result, message)
	}
	sort.Slice(result, func(i, j int) bool { return result[i].ID < result[j].ID })
	return result
}

type exportMessage struct {
	ID         int          `json:"id"`
	Date       string       `json:"date"`
	SenderID   string       `json:"senderId,omitempty"`
	Text       string       `json:"text"`
	Outgoing   bool         `json:"outgoing"`
	Views      int          `json:"views,omitempty"`
	EditDate   string       `json:"editDate,omitempty"`
	PostAuthor string       `json:"postAuthor,omitempty"`
	Media      *exportMedia `json:"media,omitempty"`
}

type exportMedia struct {
	Type     string `json:"type"`
	FileName string `json:"fileName,omitempty"`
	MIMEType string `json:"mimeType,omitempty"`
	Size     int64  `json:"size,omitempty"`
}

func toExportMessage(message *tg.Message, inputPeer tg.InputPeerClass) exportMessage {
	record := exportMessage{
		ID:         message.ID,
		Date:       time.Unix(int64(message.Date), 0).UTC().Format(time.RFC3339),
		SenderID:   peerID(message.FromID),
		Text:       message.Message,
		Outgoing:   message.Out,
		Views:      message.Views,
		PostAuthor: message.PostAuthor,
	}
	if message.EditDate > 0 {
		record.EditDate = time.Unix(int64(message.EditDate), 0).UTC().Format(time.RFC3339)
	}
	element := messages.Elem{Msg: message, Peer: inputPeer}
	if file, ok := element.File(); ok {
		media := &exportMedia{Type: "file", FileName: file.Name, MIMEType: file.MIMEType}
		if document, ok := element.Document(); ok {
			media.Size = document.Size
			if strings.HasPrefix(strings.ToLower(document.MimeType), "video/") {
				media.Type = "video"
			} else {
				media.Type = "document"
			}
		} else if _, ok := element.Photo(); ok {
			media.Type = "photo"
		}
		record.Media = media
	}
	return record
}

func writeExportHeader(writer io.Writer, sourceURL string) error {
	encodedURL, err := json.Marshal(sourceURL)
	if err != nil {
		return fmt.Errorf("encode export source: %w", err)
	}
	_, err = fmt.Fprintf(writer, "{\n\"sourceUrl\":%s,\n\"exportedAt\":%q,\n\"order\":\"newest_first\",\n\"messages\":[\n", encodedURL, time.Now().UTC().Format(time.RFC3339))
	if err != nil {
		return fmt.Errorf("write chat export header: %w", err)
	}
	return nil
}

func peerID(value tg.PeerClass) string {
	switch peer := value.(type) {
	case *tg.PeerUser:
		return "user:" + strconv.FormatInt(peer.UserID, 10)
	case *tg.PeerChat:
		return "chat:" + strconv.FormatInt(peer.ChatID, 10)
	case *tg.PeerChannel:
		return "channel:" + strconv.FormatInt(peer.ChannelID, 10)
	default:
		return ""
	}
}

func linkName(link Link) string {
	if link.Username != "" {
		return safeFilename(link.Username)
	}
	return "channel_" + strconv.FormatInt(link.ChannelID, 10)
}

func safeFilename(value string) string {
	value = filepath.Base(strings.ReplaceAll(value, "\\", "/"))
	var cleaned strings.Builder
	for _, r := range value {
		if r == '/' || r == '\\' || unicode.IsControl(r) {
			cleaned.WriteByte('_')
			continue
		}
		cleaned.WriteRune(r)
	}
	result := strings.TrimSpace(cleaned.String())
	if result == "" || result == "." || result == ".." {
		return "telegram_file"
	}
	if len(result) > 180 {
		extension := filepath.Ext(result)
		if len(extension) > 20 {
			extension = ""
		}
		base := strings.TrimSuffix(result, extension)
		limit := 180 - len(extension)
		var shortened strings.Builder
		for _, r := range base {
			if shortened.Len()+utf8.RuneLen(r) > limit {
				break
			}
			shortened.WriteRune(r)
		}
		result = shortened.String() + extension
	}
	return result
}

func replaceFile(partPath, finalPath string) error {
	if err := os.Rename(partPath, finalPath); err != nil {
		return fmt.Errorf("commit output file: %w", err)
	}
	return nil
}

func availablePath(path string) (string, error) {
	if _, err := os.Stat(path); errors.Is(err, os.ErrNotExist) {
		return path, nil
	} else if err != nil {
		return "", fmt.Errorf("inspect output path: %w", err)
	}
	extension := filepath.Ext(path)
	base := strings.TrimSuffix(path, extension)
	for suffix := 2; ; suffix++ {
		candidate := fmt.Sprintf("%s_%d%s", base, suffix, extension)
		if _, err := os.Stat(candidate); errors.Is(err, os.ErrNotExist) {
			return candidate, nil
		} else if err != nil {
			return "", fmt.Errorf("inspect output path: %w", err)
		}
	}
}

type progressWriter struct {
	writer     io.Writer
	total      int64
	written    int64
	lastUpdate time.Time
	callback   func(int64) error
}

func (w *progressWriter) Write(data []byte) (int, error) {
	n, err := w.writer.Write(data)
	w.written += int64(n)
	now := time.Now()
	if w.callback != nil && (w.lastUpdate.IsZero() || now.Sub(w.lastUpdate) >= 250*time.Millisecond || (w.total > 0 && w.written >= w.total)) {
		w.lastUpdate = now
		if callbackErr := w.callback(w.written); callbackErr != nil {
			return n, callbackErr
		}
	}
	return n, err
}

type countingWriter struct {
	writer  io.Writer
	written int64
}

type rateLimitedWriter struct {
	ctx            context.Context
	writer         io.Writer
	bytesPerSecond int64
}

func (w *rateLimitedWriter) Write(data []byte) (int, error) {
	written := 0
	chunkSize := w.bytesPerSecond / 10
	if chunkSize < 1 {
		chunkSize = 1
	} else if chunkSize > 1<<20 {
		chunkSize = 1 << 20
	}
	for len(data) > 0 {
		if chunkSize > int64(len(data)) {
			chunkSize = int64(len(data))
		}
		delay := time.Duration(int64(time.Second) * chunkSize / w.bytesPerSecond)
		if delay < time.Nanosecond {
			delay = time.Nanosecond
		}
		timer := time.NewTimer(delay)
		select {
		case <-w.ctx.Done():
			timer.Stop()
			return written, w.ctx.Err()
		case <-timer.C:
		}
		n, err := w.writer.Write(data[:chunkSize])
		written += n
		if err != nil {
			return written, err
		}
		if n != int(chunkSize) {
			return written, io.ErrShortWrite
		}
		data = data[n:]
	}
	return written, nil
}

func limitDownloadWriter(ctx context.Context, writer io.Writer, bytesPerSecond int64) io.Writer {
	if bytesPerSecond <= 0 {
		return writer
	}
	return &rateLimitedWriter{ctx: ctx, writer: writer, bytesPerSecond: bytesPerSecond}
}

func (w *countingWriter) Write(data []byte) (int, error) {
	n, err := w.writer.Write(data)
	w.written += int64(n)
	return n, err
}

func writeProgress(callback ProgressFunc, value Progress) error {
	if callback != nil {
		return callback(value)
	}
	return nil
}

func writeLog(callback LogFunc, level, message string) error {
	if callback != nil {
		return callback(level, message)
	}
	return nil
}
