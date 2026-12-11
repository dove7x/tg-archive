package archive

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"log"
	"log/slog"
	"os"
	"regexp"
	"strconv"
	"math/rand/v2"
	"path/filepath"
	"strings"
	"time"

	"github.com/gotd/td/telegram/uploader"
	"github.com/gotd/td/tg"
	"github.com/iyear/tdl/archive/store"
	"github.com/iyear/tdl/pkg/consts"
)

type ChannelExporter struct {
	Runtime *Runtime
	Store   *store.Store
}

func (e *ChannelExporter) CreateChannel(ctx context.Context, title, about string) (int64, error) {
	res, err := e.Runtime.API.ChannelsCreateChannel(ctx, &tg.ChannelsCreateChannelRequest{Broadcast: true, Title: title, About: about})
	if err != nil {
		return 0, err
	}
	switch x := res.(type) {
	case *tg.Updates:
		for _, c := range x.Chats {
			if ch, ok := c.(*tg.Channel); ok {
				e.Runtime.Peers.Channel(ch)
				return ch.ID, nil
			}
		}
	case *tg.UpdatesCombined:
		for _, c := range x.Chats {
			if ch, ok := c.(*tg.Channel); ok {
				e.Runtime.Peers.Channel(ch)
				return ch.ID, nil
			}
		}
	}
	return 0, fmt.Errorf("channel id not returned")
}

func (e *ChannelExporter) SendMedia(ctx context.Context, peer tg.InputPeerClass, path, mime, caption string) (int64, error) {
	f, err := os.Open(path)
	if err != nil {
		return 0, err
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil {
		return 0, err
	}
	in, err := uploader.NewUploader(e.Runtime.API).WithThreads(4).Upload(ctx, uploader.NewUpload(filepath.Base(path), f, st.Size()))
	if err != nil {
		return 0, err
	}
	var media tg.InputMediaClass
	if strings.HasPrefix(strings.ToLower(mime), "image/") {
		media = &tg.InputMediaUploadedPhoto{File: in}
	} else {
		media = &tg.InputMediaUploadedDocument{File: in, MimeType: mime}
	}
	res, err := e.Runtime.API.MessagesSendMedia(ctx, &tg.MessagesSendMediaRequest{Peer: peer, Media: media, Message: caption, RandomID: time.Now().UnixNano()})
	if err != nil {
		return 0, err
	}
	return updateMessageID(res)
}

// SendMediaToTopic is SendMedia that also drops the media into a specific
// forum topic, matching SendMessageToTopic's addressing.
func (e *ChannelExporter) SendMediaToTopic(ctx context.Context, peer tg.InputPeerClass, path, mime, caption string, topicID int) (int64, error) {
	f, err := os.Open(path)
	if err != nil {
		return 0, err
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil {
		return 0, err
	}
	in, err := uploader.NewUploader(e.Runtime.API).WithThreads(4).Upload(ctx, uploader.NewUpload(filepath.Base(path), f, st.Size()))
	if err != nil {
		return 0, err
	}
	var media tg.InputMediaClass
	if strings.HasPrefix(strings.ToLower(mime), "image/") {
		media = &tg.InputMediaUploadedPhoto{File: in}
	} else {
		media = &tg.InputMediaUploadedDocument{File: in, MimeType: mime}
	}
	req := &tg.MessagesSendMediaRequest{Peer: peer, Media: media, Message: caption, RandomID: time.Now().UnixNano()}
	if topicID > 1 {
		req.SetReplyTo(&tg.InputReplyToMessage{TopMsgID: topicID})
	}
	res, err := e.Runtime.API.MessagesSendMedia(ctx, req)
	if err != nil {
		return 0, err
	}
	return updateMessageID(res)
}

func updateMessageID(v tg.UpdatesClass) (int64, error) {
	switch x := v.(type) {
	case *tg.Updates:
		for _, u := range x.Updates {
			if m, ok := u.(*tg.UpdateMessageID); ok {
				return int64(m.ID), nil
			}
		}
	case *tg.UpdatesCombined:
		for _, u := range x.Updates {
			if m, ok := u.(*tg.UpdateMessageID); ok {
				return int64(m.ID), nil
			}
		}
	}
	return 0, fmt.Errorf("telegram response did not contain destination message id")
}

// CopyMessage uses Telegram's native forwardMessages with DropAuthor=true.
// This is the MTProto API's "copy" semantics in the gotd version used by this project.
// mapForwardedMessageIDs maps Telegram's UpdateMessageID acknowledgements by
// random_id. Never rely on response ordering: Telegram may interleave updateMessageID
// and updateNewChannelMessage constructors in the Updates result.
func mapForwardedMessageIDs(v tg.UpdatesClass, sourceIDs []int, randomIDs []int64) (map[int]int64, error) {
	if len(sourceIDs) != len(randomIDs) {
		return nil, fmt.Errorf("forward mapping input mismatch: ids=%d random_ids=%d", len(sourceIDs), len(randomIDs))
	}
	randomToSource := make(map[int64]int, len(randomIDs))
	for i, randomID := range randomIDs {
		randomToSource[randomID] = sourceIDs[i]
	}
	out := make(map[int]int64, len(sourceIDs))
	var updates []tg.UpdateClass
	switch x := v.(type) {
	case *tg.Updates:
		updates = x.Updates
	case *tg.UpdatesCombined:
		updates = x.Updates
	default:
		return nil, fmt.Errorf("unexpected forwardMessages result %T", v)
	}
	for _, u := range updates {
		if ack, ok := u.(*tg.UpdateMessageID); ok {
			if sourceID, exists := randomToSource[ack.RandomID]; exists {
				out[sourceID] = int64(ack.ID)
			}
		}
	}
	if len(out) != len(sourceIDs) {
		return out, fmt.Errorf("forwardMessages returned %d/%d UpdateMessageID mappings", len(out), len(sourceIDs))
	}
	return out, nil
}

func (e *ChannelExporter) CopyMessage(ctx context.Context, source, destination tg.InputPeerClass, messageID, topicID int) (int64, error) {
	req := &tg.MessagesForwardMessagesRequest{
		FromPeer: source, ToPeer: destination, ID: []int{messageID}, RandomID: []int64{time.Now().UnixNano()}, DropAuthor: true,
	}
	if topicID > 1 {
		// Topic 1 is General, which is the default target and needs no flag.
		req.SetTopMsgID(topicID)
	}
	res, err := e.Runtime.API.MessagesForwardMessages(ctx, req)
	if err != nil {
		return 0, err
	}
	return updateMessageID(res)
}

// SendMessage re-posts text content as a fresh message authored by the archive
// account. Unlike forwardMessages, a newly authored message is not subject to
// the source chat's no-forwards (protected content) restriction.
func (e *ChannelExporter) SendMessage(ctx context.Context, peer tg.InputPeerClass, text string) (int64, error) {
	res, err := e.Runtime.API.MessagesSendMessage(ctx, &tg.MessagesSendMessageRequest{Peer: peer, Message: text, RandomID: time.Now().UnixNano()})
	if err != nil {
		return 0, err
	}
	return updateMessageID(res)
}

// SendMessageToTopic is SendMessage that also drops the message into a specific
// forum topic of a supergroup destination.
func (e *ChannelExporter) SendMessageToTopic(ctx context.Context, peer tg.InputPeerClass, text string, topicID int) (int64, error) {
	req := &tg.MessagesSendMessageRequest{Peer: peer, Message: text, RandomID: time.Now().UnixNano()}
	if topicID > 1 {
		// sendMessage carries no TopMsgID flag the way forwardMessages does;
		// the topic is addressed through an InputReplyToMessage pinned to the
		// topic's root id (topic 1 is General, which needs nothing).
		req.SetReplyTo(&tg.InputReplyToMessage{TopMsgID: topicID})
	}
	res, err := e.Runtime.API.MessagesSendMessage(ctx, req)
	if err != nil {
		return 0, err
	}
	return updateMessageID(res)
}

// buildCommentText renders a post's comment thread as one caption-text block.
//
// Channels that post a lone image/video with a short tag (e.g. "530v") put the
// real description in the comments. Forwarding only the post drops that; this
// assembles the comments back into a compact list the mirror can carry along.
// Oldest-first so it reads like the thread did.
// commentThread separates the password/extraction-key lines from ordinary
// comments. A compressed post's comment section usually holds the 解压密码 the
// poster published, buried among chatter; the mirror must surface it instead of
// letting the ordinary-comment cap drop it.
type commentThread struct {
	keys  []string // 解压密码 / 提取码 — always carried, never trimmed
	lines []string // ordinary comments, capped
}

var passKeyHints = []string{
	"密码", "密碼", "解压码", "解压密碼", "提取码", "提取密碼",
	"password", "passwd", "pwd", "pass:",
}

// isPassKeyLine reports whether a comment carries an unzip password or
// extraction code. The bare word "pass" is deliberately absent so
// "passed"/"passport" cannot match.
func isPassKeyLine(s string) bool {
	lower := strings.ToLower(s)
	for _, hint := range passKeyHints {
		if strings.Contains(lower, hint) {
			return true
		}
	}
	return false
}

// buildCommentText renders a thread: password lines first (never buried),
// ordinary comments after, each numbered.
func buildCommentText(th commentThread) string {
	if len(th.keys) == 0 && len(th.lines) == 0 {
		return ""
	}
	// GetReplies returns newest-first for both streams.
	for i, j := 0, len(th.keys)-1; i < j; i, j = i+1, j-1 {
		th.keys[i], th.keys[j] = th.keys[j], th.keys[i]
	}
	for i, j := 0, len(th.lines)-1; i < j; i, j = i+1, j-1 {
		th.lines[i], th.lines[j] = th.lines[j], th.lines[i]
	}
	var b strings.Builder
	if len(th.keys) > 0 {
		b.WriteString("🔑 解压密码")
		for i, k := range th.keys {
			b.WriteString(fmt.Sprintf("\n%d. %s", i+1, k))
		}
	}
	if len(th.lines) > 0 {
		if len(th.keys) > 0 {
			b.WriteString("\n\n")
		}
		b.WriteString("📝 评论区")
		for i, l := range th.lines {
			b.WriteString(fmt.Sprintf("\n%d. %s", i+1, l))
		}
	}
	return b.String()
}

// fetchCommentThread pulls a post's comment section, keeping every password
// line and capping ordinary comments at limit. It scans beyond limit so a key
// posted deep in the thread is not missed, but bounds the total scan so a
// viral thread cannot trigger an unbounded number of API requests.
func (e *ChannelExporter) fetchCommentThread(ctx context.Context, peer tg.InputPeerClass, msgID, limit int) (commentThread, error) {
	if limit <= 0 || limit > 50 {
		limit = 20
	}
	var th commentThread
	offsetID := 0
	scanned := 0
	maxScan := limit * 5
	if maxScan < 100 {
		maxScan = 100
	}
	if maxScan > 300 {
		maxScan = 300
	}
	for scanned < maxScan {
		res, err := e.Runtime.API.MessagesGetReplies(ctx, &tg.MessagesGetRepliesRequest{
			Peer:       peer,
			MsgID:      msgID,
			OffsetID:   offsetID,
			OffsetDate: 0,
			AddOffset:  0,
			Limit:      20,
		})
		if err != nil {
			return th, err
		}
		mod, ok := res.AsModified()
		if !ok {
			return th, nil
		}
		msgs := mod.GetMessages()
		if len(msgs) == 0 {
			break
		}
		for _, mc := range msgs {
			m, ok := mc.(*tg.Message)
			if !ok {
				continue
			}
			sm := store.FromTG(m)
			t := strings.TrimSpace(sm.Text)
			if t == "" {
				t = strings.TrimSpace(sm.Caption)
			}
			if t == "" {
				continue
			}
			if isPassKeyLine(t) {
				th.keys = append(th.keys, t)
			} else if len(th.lines) < limit {
				th.lines = append(th.lines, t)
			}
			offsetID = m.ID
			scanned++
		}
		if len(msgs) < 20 {
			break
		}
	}
	return th, nil
}

// fallbackText picks the body worth re-sending when the native copy fails:
// prefer the message text, fall back to the media caption.
func fallbackText(view store.MessageView) string {
	if t := strings.TrimSpace(view.Text); t != "" {
		return t
	}
	return strings.TrimSpace(view.Caption)
}

// TGA_DEST_SHOW_SENDER=1 puts the sender name/username back into the footer.
// TGA_DEST_NO_FOOTER=1 skips the annotation entirely. Both are read per call so
// a restart is not needed to change them.
func envEnabled(name string) bool {
	switch strings.ToLower(strings.TrimSpace(os.Getenv(name))) {
	case "1", "true", "yes", "on":
		return true
	}
	return false
}


// hashtagRE matches a Telegram hashtag: # followed by letters, digits or _.
var hashtagRE = regexp.MustCompile(`#([\p{L}\p{N}_]+)`)

// messageTags returns the lowercased hashtags carried by a message body or
// caption. Routing is case-insensitive so #VIP and #vip land in the same place.
func messageTags(m store.Message) []string {
	src := m.Text
	if src == "" {
		src = m.Caption
	} else if m.Caption != "" {
		src += " " + m.Caption
	}
	if src == "" {
		return nil
	}
	var out []string
	for _, hit := range hashtagRE.FindAllStringSubmatch(src, -1) {
		out = append(out, strings.ToLower(hit[1]))
	}
	return out
}

// forwardDelay returns a random pause before the next realtime forward.
//
// Realtime forwarding used to fire as fast as the archive loop produced
// messages, which is both a server-side FLOOD_WAIT magnet and a very obvious
// machine pattern. A randomised gap (default 3-8s, TGA_FWD_DELAY_MIN /
// TGA_FWD_DELAY_MAX) keeps the stream looking like a person re-posting.
// Batch backfill does not go through here on purpose: replaying history has to
// finish, and the exporter's own per-message idempotency already bounds it.
func forwardDelay() time.Duration {
	lo, hi := 3, 8
	if v := strings.TrimSpace(os.Getenv("TGA_FWD_DELAY_MIN")); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n >= 0 {
			lo = n
		}
	}
	if v := strings.TrimSpace(os.Getenv("TGA_FWD_DELAY_MAX")); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n >= lo {
			hi = n
		}
	}
	if hi <= 0 {
		return 0
	}
	return time.Duration(lo+rand.IntN(hi-lo+1)) * time.Second
}

func (e *ChannelExporter) annotateCopy(ctx context.Context, peer tg.InputPeerClass, messageID int, view store.MessageView) error {
	// Off by default. Editing the copied message rewrites its caption/text
	// without entities, so every #hashtag, link and formatting mark in the
	// original is dropped; for media posts the edit also fails outright
	// because the request carries no media. Neither is acceptable for a
	// mirror whose whole point is keeping the source intact, so the footer is
	// opt-in only (TGA_DEST_FOOTER=1) and skipped for media messages anyway.
	if !envEnabled("TGA_DEST_FOOTER") {
		return nil
	}
	if view.MediaSHA256 != "" || view.MediaType != "" {
		return nil
	}
	author := strings.TrimSpace(view.SenderName)
	if view.SenderUsername != "" {
		author += " @" + view.SenderUsername
	}
	if author == "" {
		author = "Unknown sender"
	}
	// Default is anonymous: the sender name and username are never written into
	// a destination. The source locator stays so an entry can still be traced
	// back to the archived message. TGA_DEST_SHOW_SENDER=1 restores the author.
	var footer string
	if envEnabled("TGA_DEST_SHOW_SENDER") {
		footer = fmt.Sprintf("\n\n— %s · source %d/%d · %s", author, view.ChatID, view.MessageID, time.Unix(view.Date, 0).Format(time.RFC3339))
	} else {
		footer = fmt.Sprintf("\n\n— source %d/%d · %s", view.ChatID, view.MessageID, time.Unix(view.Date, 0).Format(time.RFC3339))
	}
	text := view.Text
	if text == "" {
		text = view.Caption
	}
	if text == "" {
		text = footer
	} else {
		text += footer
	}
	_, err := e.Runtime.API.MessagesEditMessage(ctx, &tg.MessagesEditMessageRequest{Peer: peer, ID: messageID, Message: text})
	return err
}

func missingMediaGroupMessages(group []store.Message, existing map[int]int64) ([]store.Message, map[int]int64) {
	out := make([]store.Message, 0, len(group))
	mapped := make(map[int]int64, len(existing))
	for _, msg := range group {
		if destID, ok := existing[msg.MessageID]; ok {
			mapped[msg.MessageID] = destID
			continue
		}
		out = append(out, msg)
	}
	return out, mapped
}

type MediaGroup struct {
	Messages    []store.Message
	Destination store.Destination
}

// MirrorMediaGroup forwards all currently-missing messages in one
// messages.forwardMessages request. We intentionally choose the "missing only"
// idempotency strategy: re-sending an already archived member would create a
// duplicate album in the destination. A partially archived album therefore keeps
// its existing mappings and forwards only the missing members.
func (e *ChannelExporter) MirrorMediaGroup(ctx context.Context, group MediaGroup) (map[int]int64, error) {
	out := make(map[int]int64, len(group.Messages))
	if len(group.Messages) == 0 {
		return out, nil
	}
	if group.Destination.Kind != "telegram" || !group.Destination.ChatID.Valid {
		return out, fmt.Errorf("media group destination is not a Telegram chat")
	}
	groupedID := group.Messages[0].GroupedID
	if groupedID == 0 {
		return out, fmt.Errorf("media group has no grouped_id")
	}
	for _, msg := range group.Messages {
		if msg.ChatID != group.Messages[0].ChatID || msg.GroupedID != groupedID {
			return out, fmt.Errorf("invalid media group: chat/grouped_id mismatch")
		}
	}

	source, err := Resolve(ctx, e.Runtime, fmt.Sprint(group.Messages[0].ChatID))
	if err != nil {
		return out, err
	}
	target, err := Resolve(ctx, e.Runtime, fmt.Sprint(group.Destination.ChatID.Int64))
	if err != nil {
		return out, err
	}

	rows := make(map[int]int64, len(group.Messages))
	existing := make(map[int]int64, len(group.Messages))
	for _, msg := range group.Messages {
		row, rowErr := e.Store.RowID(ctx, msg.ChatID, msg.MessageID)
		if rowErr != nil {
			return out, rowErr
		}
		rows[msg.MessageID] = row
		if destMsg, exportErr := e.Store.Exported(ctx, row, group.Destination.ID); exportErr == nil {
			existing[msg.MessageID] = destMsg
		}
	}
	missing, alreadyMapped := missingMediaGroupMessages(group.Messages, existing)
	for msgID, destMsg := range alreadyMapped {
		out[msgID] = destMsg
	}
	if len(missing) == 0 {
		log.Printf("archive media group grouped_id=%d messages=%d success=%d failed=0 destination=%d (idempotent)", groupedID, len(group.Messages), len(out), group.Destination.ID)
		return out, nil
	}

	ids := make([]int, 0, len(missing))
	randomIDs := make([]int64, 0, len(missing))
	for _, msg := range missing {
		ids = append(ids, msg.MessageID)
		randomIDs = append(randomIDs, time.Now().UnixNano()+int64(msg.MessageID))
	}
	// 媒体组也要按标签分话题。GetHistory 从新到旧迭代，group.Messages 是
	// 新→旧顺序，caption 在最早那条（组尾），所以不能只取 [0]：遍历全组，
	// 找第一条能路由到非 General 话题的消息，否则整个相册会被原生 forward
	// 直接丢进 General——这正是"多图/多视频转发全进 General"的根因。
	topicID := 0
	for _, gm := range group.Messages {
		if v, verr := e.Store.MessageView(ctx, gm.ChatID, gm.MessageID); verr == nil {
			if tid := e.topicFor(ctx, group.Destination.ID, v); tid > 1 {
				topicID = tid
				break
			}
		}
	}
	if topicID <= 1 && group.Destination.DefaultTopicID > 1 {
		topicID = group.Destination.DefaultTopicID
	}
	fwdReq := &tg.MessagesForwardMessagesRequest{
		FromPeer: source.InputPeer(), ToPeer: target.InputPeer(), ID: ids, RandomID: randomIDs, DropAuthor: true,
	}
	if topicID > 1 {
		fwdReq.SetTopMsgID(topicID)
	}
	res, forwardErr := e.Runtime.API.MessagesForwardMessages(ctx, fwdReq)
	mapped := map[int]int64{}
	if forwardErr == nil {
		mapped, forwardErr = mapForwardedMessageIDs(res, ids, randomIDs)
	}

	mappings := make([]store.ExportMapping, 0, len(missing))
	fallbackReasons := make(map[int]string)
	failed := 0
	for _, msg := range missing {
		destMsg, ok := mapped[msg.MessageID]
		if !ok || forwardErr != nil {
			view, viewErr := e.Store.MessageView(ctx, msg.ChatID, msg.MessageID)
			if viewErr == nil && view.MediaSHA256 != "" {
				p := filepath.Join(consts.DataDir, "archive", "objects", view.MediaSHA256[:2], view.MediaSHA256[2:4], view.MediaSHA256)
				if _, statErr := os.Stat(p); statErr == nil {
					destMsg, viewErr = e.SendMedia(ctx, target.InputPeer(), p, view.MediaMime, view.Caption)
					if viewErr == nil {
						out[msg.MessageID] = destMsg
						fallbackReasons[msg.MessageID] = fmt.Sprintf("grouped_id=%d native forward failed: %v", groupedID, forwardErr)
						mappings = append(mappings, store.ExportMapping{RowID: rows[msg.MessageID], DestinationID: group.Destination.ID, DestinationMessageID: destMsg, GroupedID: groupedID})
						continue
					}
				}
			}
			if forwardErr == nil {
				forwardErr = fmt.Errorf("missing UpdateMessageID mapping for source message %d", msg.MessageID)
			}
			if viewErr != nil && !strings.Contains(viewErr.Error(), "grouped_id") {
				forwardErr = fmt.Errorf("group fallback failed for source message %d: %w (native: %v)", msg.MessageID, viewErr, forwardErr)
			}
			failed++
			mappings = append(mappings, store.ExportMapping{RowID: rows[msg.MessageID], DestinationID: group.Destination.ID, DestinationMessageID: 0, GroupedID: groupedID, Err: forwardErr})
			continue
		}
		out[msg.MessageID] = destMsg
		if view, viewErr := e.Store.MessageView(ctx, msg.ChatID, msg.MessageID); viewErr == nil {
			if annotationErr := e.annotateCopy(ctx, target.InputPeer(), int(destMsg), view); annotationErr != nil {
				log.Printf("archive media group grouped_id=%d message=%d annotation failed: %v", groupedID, msg.MessageID, annotationErr)
			}
		}
		mappings = append(mappings, store.ExportMapping{RowID: rows[msg.MessageID], DestinationID: group.Destination.ID, DestinationMessageID: destMsg, GroupedID: groupedID})
	}
	if err := e.Store.MarkExportsBatch(ctx, mappings); err != nil {
		return out, err
	}
	for msgID, reason := range fallbackReasons {
		if err := e.Store.SetExportFallback(ctx, rows[msgID], group.Destination.ID, reason); err != nil {
			return out, err
		}
	}
	log.Printf("archive media group grouped_id=%d messages=%d success=%d failed=%d destination=%d", groupedID, len(group.Messages), len(out), failed, group.Destination.ID)
	if failed > 0 {
		return out, fmt.Errorf("media group grouped_id=%d partially failed: %d/%d", groupedID, failed, len(group.Messages))
	}
	return out, nil
}

// contentFingerprint identifies a post by what it says rather than by its id.
//
// A hand-posted copy in the destination carries no source marker, so the only
// reliable way to notice "this is already there" is to compare content. Text
// is normalised (whitespace collapsed, lowercased) and combined with the media
// shape, because the same caption over different media is a different post.
func contentFingerprint(text, caption, mediaKind string) string {
	raw := strings.ToLower(strings.TrimSpace(text + " " + caption))
	raw = strings.Join(strings.Fields(raw), " ")
	kind := normalizeMediaKind(mediaKind)
	if raw == "" && kind == "" {
		return ""
	}
	sum := sha256.Sum256([]byte(raw + "|" + kind))
	return hex.EncodeToString(sum[:])
}

// normalizeMediaKind collapses the two vocabularies this codebase uses for
// media: the ingest side stores image/video/file/audio, the MTProto read side
// sees MessageMediaPhoto and Documents. Fingerprints are compared across those
// two views, so they must agree on one spelling or nothing ever matches.
func normalizeMediaKind(k string) string {
	switch strings.ToLower(k) {
	case "image", "photo":
		return "photo"
	case "video":
		return "video"
	case "audio", "voice", "music":
		return "audio"
	case "file", "doc", "document":
		return "file"
	case "sticker":
		return "sticker"
	case "":
		return ""
	}
	return "other"
}

// SyncDestinationFingerprints indexes what a destination already contains so a
// mirror can skip it. The window is bounded: reading a whole archive would be
// slow and the point is to avoid re-posting recent duplicates.
func (e *ChannelExporter) SyncDestinationFingerprints(ctx context.Context, destinationID int64, limit int) (int, error) {
	d, err := e.Store.Destination(ctx, destinationID)
	if err != nil {
		return 0, err
	}
	if !d.ChatID.Valid {
		return 0, fmt.Errorf("destination has no chat id")
	}
	if limit <= 0 || limit > 3000 {
		limit = 1000
	}
	peer, err := Resolve(ctx, e.Runtime, fmt.Sprint(d.ChatID.Int64))
	if err != nil {
		return 0, err
	}
	target := peer.InputPeer()
	var fps []string
	offsetID := 0
	for len(fps) < limit {
		req := &tg.MessagesGetHistoryRequest{Peer: target, Limit: 100, OffsetID: offsetID}
		res, err := e.Runtime.API.MessagesGetHistory(ctx, req)
		if err != nil {
			return 0, err
		}
		msgs, ok := res.(*tg.MessagesChannelMessages)
		if !ok || len(msgs.Messages) == 0 {
			break
		}
		for _, m := range msgs.Messages {
			msg, ok := m.(*tg.Message)
			if !ok {
				continue
			}
			if fp := contentFingerprint(msg.Message, "", messageMediaKind(msg)); fp != "" {
				fps = append(fps, fp)
			}
			if msg.ID < offsetID || offsetID == 0 {
				offsetID = msg.ID
			}
		}
		if len(msgs.Messages) < 100 {
			break
		}
	}
	if err := e.Store.ReplaceDestinationFingerprints(ctx, destinationID, fps); err != nil {
		return 0, err
	}
	return len(fps), nil
}

// mediaKind names the media of a message in the same vocabulary the ingest
// side stores, so a fingerprint computed here matches one computed from the
// archive row.
func messageMediaKind(m *tg.Message) string {
	media, ok := m.GetMedia()
	if !ok {
		return ""
	}
	switch v := media.(type) {
	case *tg.MessageMediaPhoto:
		return "photo"
	case *tg.MessageMediaDocument:
		doc, ok := v.GetDocument()
		if !ok {
			return "file"
		}
		if d, ok := doc.(*tg.Document); ok {
			for _, attr := range d.Attributes {
				switch a := attr.(type) {
				case *tg.DocumentAttributeVideo:
					_ = a
					return "video"
				case *tg.DocumentAttributeAudio:
					return "audio"
				case *tg.DocumentAttributeSticker:
					return "sticker"
				}
			}
			if strings.HasPrefix(d.MimeType, "video/") {
				return "video"
			}
			if strings.HasPrefix(d.MimeType, "audio/") {
				return "audio"
			}
		}
		return "file"
	}
	return "other"
}

// topicFor picks the forum topic a post belongs in for one destination.
//
// Topics are cached at sync time; a destination without cached topics (or a
// destination that is not a forum) yields 0, which keeps the message in
// General exactly as before this feature existed.
func (e *ChannelExporter) topicFor(ctx context.Context, destinationID int64, view store.MessageView) int {
	// 不再因为 topics 缓存空就早退：手动映射(tag_topic_overrides)不应被
	// 缓存拖累，缓存空时 PickTopicWithOverrides 会信任显式配置。
	topics, _ := e.Store.DestinationTopics(ctx, destinationID)
	// 分流标签来自多源：正文/caption 的 #标签、番号（前缀+完整码）以及
	// 文件名里的词。文件名对图/视频/压缩包尤其关键——很多频道只把番号
	// 放在文件名，正文只有一句 "530v"。
	tags := store.ContentTags(view.Text, view.Caption, view.FileName)
	overrides, oerr := e.Store.TagTopicOverrides(ctx, destinationID)
	if oerr != nil {
		overrides = nil
	}
	return store.PickTopicWithOverrides(topics, overrides, tags, view.Text+" "+view.Caption)
}

// SyncDestinationTopics fetches the forum topics of a destination and caches
// them locally. It is safe to call repeatedly; the cache is replaced wholesale.
func (e *ChannelExporter) SyncDestinationTopics(ctx context.Context, destinationID int64) (int, error) {
	d, err := e.Store.Destination(ctx, destinationID)
	if err != nil {
		return 0, err
	}
	if !d.ChatID.Valid {
		return 0, fmt.Errorf("destination has no chat id")
	}
	peer, err := Resolve(ctx, e.Runtime, fmt.Sprint(d.ChatID.Int64))
	if err != nil {
		return 0, err
	}
	input, ok := peer.InputPeer().(*tg.InputPeerChannel)
	if !ok {
		return 0, fmt.Errorf("destination is not a channel")
	}
	res, err := e.Runtime.API.MessagesGetForumTopics(ctx, &tg.MessagesGetForumTopicsRequest{
		Peer:        input,
		OffsetDate:  0,
		OffsetID:    0,
		OffsetTopic: 0,
		Limit:       200,
	})
	if err != nil {
		return 0, err
	}
	var topics []store.DestinationTopic
	for _, t := range res.GetTopics() {
		ft, ok := t.(*tg.ForumTopic)
		if !ok {
			continue
		}
		if ft.TitleMissing || ft.Title == "" {
			continue
		}
		topics = append(topics, store.DestinationTopic{
			TopicID:  ft.ID,
			Title:    ft.Title,
			Keywords: store.SplitTopicKeywords(ft.Title),
		})
	}
	if err := e.Store.ReplaceDestinationTopics(ctx, destinationID, topics); err != nil {
		return 0, err
	}
	return len(topics), nil
}

func (e *ChannelExporter) exportOne(ctx context.Context, msg store.Message, dest store.Destination) error {
	row, err := e.Store.RowID(ctx, msg.ChatID, msg.MessageID)
	if err != nil {
		return err
	}
	// A record already marked sent means this destination is done. Any other
	// error (a busy DB, a canceled query) must not be read as "not exported":
	// being wrong in that direction duplicates the post.
	if _, eerr := e.Store.Exported(ctx, row, dest.ID); eerr == nil {
		return nil
	} else if !errors.Is(eerr, sql.ErrNoRows) {
		return eerr
	}
	source, err := Resolve(ctx, e.Runtime, fmt.Sprint(msg.ChatID))
	if err != nil {
		return err
	}
	target, err := Resolve(ctx, e.Runtime, fmt.Sprint(dest.ChatID.Int64))
	if err != nil {
		return err
	}
	view, err := e.Store.MessageView(ctx, msg.ChatID, msg.MessageID)
	if err != nil {
		return err
	}

	// Skip content the destination already holds: a hand-posted copy carries no
	// source marker, so it can only be recognised by what it says.
	if fp := contentFingerprint(view.Text, view.Caption, view.MediaType); fp != "" {
		if dup, derr := e.Store.HasDestinationFingerprint(ctx, dest.ID, fp); derr == nil && dup {
			// Record it as exported so the next pass does not re-check it.
			return e.Store.MarkExport(ctx, row, dest.ID, 0, nil)
		}
	}
	topicID := e.topicFor(ctx, dest.ID, view)
	// 没匹配到任何标签时，落操作者指定的默认话题（0=保持 General）。
	if topicID <= 1 && dest.DefaultTopicID > 1 {
		topicID = dest.DefaultTopicID
	}
	mid, err := e.CopyMessage(ctx, source.InputPeer(), target.InputPeer(), msg.MessageID, topicID)
	fallbackReason := ""
	if err != nil {
		// Protected (no-forwards) sources reject the native copy server-side.
		// Re-sending from local data produces a fresh message authored by the
		// archive account and is not subject to the source restriction.
		fallbackReason = err.Error()
		if view.MediaSHA256 != "" {
			p := filepath.Join(consts.DataDir, "archive", "objects", view.MediaSHA256[:2], view.MediaSHA256[2:4], view.MediaSHA256)
			if _, e2 := os.Stat(p); e2 == nil {
				mid, err = e.SendMediaToTopic(ctx, target.InputPeer(), p, view.MediaMime, view.Caption, topicID)
			}
		}
		if err != nil {
			if text := fallbackText(view); text != "" {
				// pure text, or a media object that is missing locally
				mid, err = e.SendMessageToTopic(ctx, target.InputPeer(), text, topicID)
			} else {
				err = fmt.Errorf("copy fallback unavailable: native copy failed: %w", err)
			}
		}
	}
	if err == nil && mid > 0 {
		if aerr := e.annotateCopy(ctx, target.InputPeer(), int(mid), view); aerr != nil {
			// The copy exists in the destination. Recording the export as failed
			// because its author footer could not be edited would forward the
			// same post again on the next pass and duplicate it, so only log it.
			slog.Default().Warn("export: copy succeeded but annotation failed",
				slog.Int64("destination_chat_id", dest.ChatID.Int64),
				slog.Int("destination_message_id", int(mid)),
				slog.String("error", aerr.Error()))
		}
	}
	// 评论区描述：主帖转成功后再拉该帖的评论，合成一条文字描述跟发到同
	// 一话题。源频道常把「图/视频 + 短标签」发正文、把真正描述放评论区，
	// 只转正文会丢实质内容。失败只记录：主帖已落位，不能为了一条描述把
	// 导出标成失败，否则下次重跑会把主帖再发一遍。
	if err == nil && mid > 0 && view.ReplyCount > 0 {
		th, cerr := e.fetchCommentThread(ctx, source.InputPeer(), msg.MessageID, 20)
		if cerr == nil && (len(th.keys) > 0 || len(th.lines) > 0) {
			if text := buildCommentText(th); text != "" {
				if _, serr := e.SendMessageToTopic(ctx, target.InputPeer(), text, topicID); serr != nil {
					slog.Default().Warn("export: comment description forward failed",
						slog.Int64("destination_chat_id", dest.ChatID.Int64),
						slog.Int("source_message_id", msg.MessageID),
						slog.String("error", serr.Error()))
				}
			}
		}
	}
		if me := e.Store.MarkExport(ctx, row, dest.ID, mid, err); me != nil {
		return me
	}
	if fallbackReason != "" && err == nil {
		_ = e.Store.SetExportFallback(ctx, row, dest.ID, fallbackReason)
	}
	return err
}

func (e *ChannelExporter) ExportMessages(ctx context.Context, msgs []store.Message) error {
	return e.exportMessages(ctx, msgs, true)
}

// ExportMessagesUnpaced is ExportMessages without the 3–8s forward delay.
// Backfill replays history in bulk and must not be throttled by the pacing
// meant to make *realtime* forwards look human; the per-message idempotency
// already bounds it (see forwardDelay's own doc comment).
func (e *ChannelExporter) ExportMessagesUnpaced(ctx context.Context, msgs []store.Message) error {
	return e.exportMessages(ctx, msgs, false)
}

func (e *ChannelExporter) exportMessages(ctx context.Context, msgs []store.Message, paced bool) error {
	if e == nil || e.Store == nil || len(msgs) == 0 {
		return nil
	}
	t, err := e.Store.Target(ctx, msgs[0].ChatID)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	if t.ArchiveMode == "local" {
		return nil
	}
	dests, err := e.Store.TargetDestinations(ctx, msgs[0].ChatID)
	if err != nil {
		return err
	}
	// Forward pacing applies only when there is a destination to mirror to.
	// A local-only archive returns above (ArchiveMode == "local"); this helper
	// is also skipped when no destination accepts the post, so a backfill never
	// pays the 3–8s delay unless it is actually forwarding something.
	waitForward := func() error {
		if !paced {
			return nil
		}
		if d := forwardDelay(); d > 0 {
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(d):
			}
		}
		return nil
	}
	// Tag routing: when a chat has rules, only the destinations whose tags
	// match the message receive it. No rules at all keeps the old behaviour
	// (every attached destination gets everything).
	routes, rerr := e.Store.TagRoutes(ctx, msgs[0].ChatID)
	if rerr != nil {
		routes = nil
	}
	destAllows := func(msg store.Message, dest store.Destination) bool {
		if len(routes) == 0 {
			return true
		}
		tags, configured := routes[dest.ID]
		if !configured {
			return false
		}
		if len(tags) == 0 {
			return true
		}
		have := messageTags(msg)
		for _, want := range tags {
			if want == "" {
				return true // fallback destination: #anything not routed elsewhere
			}
			for _, h := range have {
				if h == want {
					return true
				}
			}
		}
		return false
	}
	groups := make(map[int64][]store.Message)
	groupOrder := make([]int64, 0)
	var firstErr error
	// One failing destination or message must not abort the rest of the batch:
	// the remaining posts are independent and the failed one is recorded in
	// archive_exports for the next pass.
	recordErr := func(err error) {
		if err != nil && firstErr == nil {
			firstErr = err
		}
		slog.Default().Warn("export: message failed", slog.String("error", err.Error()))
	}
	for _, msg := range msgs {
		if msg.GroupedID != 0 {
			if _, exists := groups[msg.GroupedID]; !exists {
				groupOrder = append(groupOrder, msg.GroupedID)
			}
			groups[msg.GroupedID] = append(groups[msg.GroupedID], msg)
			continue
		}
		var targets []store.Destination
		for _, dest := range dests {
			if dest.Kind == "telegram" && dest.ChatID.Valid && destAllows(msg, dest) {
				targets = append(targets, dest)
			}
		}
		if len(targets) == 0 {
			continue
		}
		if err := waitForward(); err != nil {
			return err
		}
		for _, dest := range targets {
			recordErr(e.exportOne(ctx, msg, dest))
		}
	}
	for _, groupedID := range groupOrder {
		if len(groups[groupedID]) == 0 {
			continue
		}
		var gtargets []store.Destination
		for _, dest := range dests {
			if dest.Kind == "telegram" && dest.ChatID.Valid && destAllows(groups[groupedID][0], dest) {
				gtargets = append(gtargets, dest)
			}
		}
		if len(gtargets) == 0 {
			continue
		}
		if err := waitForward(); err != nil {
			return err
		}
		for _, dest := range gtargets {
			if _, err := e.MirrorMediaGroup(ctx, MediaGroup{Messages: groups[groupedID], Destination: dest}); err != nil {
				recordErr(err)
			}
		}
	}
	return firstErr
}

func (e *ChannelExporter) ExportMessage(ctx context.Context, msg store.Message) error {
	// The forward pause lives in ExportMessages, gated on actually having a
	// destination to mirror to: a local-only archive backfills at full speed
	// instead of crawling through a per-post 3–8s delay for nothing.
	return e.ExportMessages(ctx, []store.Message{msg})
}

func (e *ChannelExporter) ExportRecent(ctx context.Context, chatID int64, limit int) error {
	t, err := e.Store.Target(ctx, chatID)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	if t.ArchiveMode == "local" {
		return nil
	}
	msgs, err := e.Store.RecentMessages(ctx, chatID, limit)
	if err != nil {
		return err
	}
	toExport := make([]store.Message, 0, len(msgs))
	for _, m := range msgs {
		toExport = append(toExport, store.Message{ChatID: m.ChatID, MessageID: m.MessageID, SenderID: m.SenderID, Date: time.Unix(m.Date, 0), Text: m.Text, Caption: m.Caption, GroupedID: m.GroupedID, HasMedia: m.MediaSHA256 != ""})
	}
	return e.ExportMessages(ctx, toExport)
}

type Exporter struct{ channel *ChannelExporter }

func NewExporter(rt *Runtime, s *store.Store) *Exporter {
	return &Exporter{channel: &ChannelExporter{Runtime: rt, Store: s}}
}
func (e *Exporter) Export(ctx context.Context, m *tg.Message, chatID int64) error {
	if e == nil || e.channel == nil {
		return nil
	}
	return e.channel.ExportMessage(ctx, store.FromTG(m))
}
func (e *Exporter) ExportPending(ctx context.Context, chatID int64, limit int) error {
	if e == nil || e.channel == nil {
		return nil
	}
	return e.channel.ExportRecent(ctx, int64(chatID), limit)
}
func (e *Exporter) ExportMessage(ctx context.Context, m store.Message) error {
	if e == nil || e.channel == nil {
		return nil
	}
	return e.channel.ExportMessage(ctx, m)
}
func (e *Exporter) ExportMedia(ctx context.Context, chatID int64, msgID int) error {
	if e == nil || e.channel == nil {
		return nil
	}
	return e.channel.ExportMedia(ctx, chatID, msgID)
}

func (e *ChannelExporter) ExportMedia(ctx context.Context, chatID int64, msgID int) error {
	v, err := e.Store.MessageView(ctx, chatID, msgID)
	if err != nil {
		return err
	}
	return e.ExportMessage(ctx, store.Message{ChatID: chatID, MessageID: msgID, SenderID: v.SenderID, Date: time.Unix(v.Date, 0), Text: v.Text, Caption: v.Caption, HasMedia: true})
}

func (e *ChannelExporter) MirrorEdit(ctx context.Context, chatID int64, msgID int) error {
	row, err := e.Store.RowID(ctx, chatID, msgID)
	if err != nil {
		return nil
	}
	recs, err := e.Store.ExportRecords(ctx, row)
	if err != nil {
		return err
	}
	v, err := e.Store.MessageView(ctx, chatID, msgID)
	if err != nil {
		return err
	}
	for _, r := range recs {
		if !r.Destination.ChatID.Valid {
			continue
		}
		peer, err := Resolve(ctx, e.Runtime, fmt.Sprint(r.Destination.ChatID.Int64))
		if err != nil {
			return err
		}
		if err := e.annotateCopy(ctx, peer.InputPeer(), int(r.DestinationMessageID), v); err != nil {
			return err
		}
	}
	return nil
}
func (e *ChannelExporter) MirrorDelete(ctx context.Context, chatID int64, ids []int) error {
	for _, id := range ids {
		row, err := e.Store.RowID(ctx, chatID, id)
		if err != nil {
			continue
		}
		recs, err := e.Store.ExportRecords(ctx, row)
		if err != nil {
			return err
		}
		for _, r := range recs {
			if !r.Destination.ChatID.Valid {
				continue
			}
			_, err = e.Runtime.API.MessagesDeleteMessages(ctx, &tg.MessagesDeleteMessagesRequest{Revoke: true, ID: []int{int(r.DestinationMessageID)}})
			if err != nil {
				return err
			}
		}
	}
	return nil
}
