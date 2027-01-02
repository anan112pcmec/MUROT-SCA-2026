package bot

import (
	"context"
	"fmt"
	"log"
	"mime"
	"net/http"
	"path/filepath"
	"strings"

	"go.mau.fi/whatsmeow/proto/waE2E"
	"go.mau.fi/whatsmeow/types"
	"go.mau.fi/whatsmeow/types/events"
	"google.golang.org/protobuf/proto"

	"Murot-pa/bot-whatsapp/internal/cache"
	models_enums "Murot-pa/bot-whatsapp/internal/enums/models"
	"Murot-pa/bot-whatsapp/internal/helper"
	ms_models "Murot-pa/bot-whatsapp/internal/storage/meilisearch/models"
	pg_models "Murot-pa/bot-whatsapp/internal/storage/postgres/models"
)

func unwrapMessage(msg *waE2E.Message) *waE2E.Message {
	for msg != nil {
		switch {
		case msg.GetDeviceSentMessage() != nil:
			msg = msg.GetDeviceSentMessage().GetMessage()
		case msg.GetEphemeralMessage() != nil:
			msg = msg.GetEphemeralMessage().GetMessage()
		case msg.GetViewOnceMessage() != nil:
			msg = msg.GetViewOnceMessage().GetMessage()
		case msg.GetViewOnceMessageV2() != nil:
			msg = msg.GetViewOnceMessageV2().GetMessage()
		case msg.GetViewOnceMessageV2Extension() != nil:
			msg = msg.GetViewOnceMessageV2Extension().GetMessage()
		case msg.GetDocumentWithCaptionMessage() != nil:
			msg = msg.GetDocumentWithCaptionMessage().GetMessage()
		case msg.GetEditedMessage() != nil:
			msg = msg.GetEditedMessage().GetMessage()
		case msg.GetProtocolMessage() != nil && msg.GetProtocolMessage().GetEditedMessage() != nil:
			msg = msg.GetProtocolMessage().GetEditedMessage()
		default:
			return msg
		}
	}
	return nil
}

func hasQuotedContext(waMsg *waE2E.Message) bool {
	if waMsg == nil {
		return false
	}
	if ext := waMsg.GetExtendedTextMessage(); ext != nil && ext.GetContextInfo().GetStanzaID() != "" {
		return true
	}
	if img := waMsg.GetImageMessage(); img != nil && img.GetContextInfo().GetStanzaID() != "" {
		return true
	}
	if vid := waMsg.GetVideoMessage(); vid != nil && vid.GetContextInfo().GetStanzaID() != "" {
		return true
	}
	if aud := waMsg.GetAudioMessage(); aud != nil && aud.GetContextInfo().GetStanzaID() != "" {
		return true
	}
	if doc := waMsg.GetDocumentMessage(); doc != nil && doc.GetContextInfo().GetStanzaID() != "" {
		return true
	}
	return false
}

var mimeToExt = map[string]string{
	// FOTO / IMAGE
	"image/jpeg":               ".jpg",
	"image/jpg":                ".jpg",
	"image/pjpeg":              ".jpg",
	"image/png":                ".png",
	"image/webp":               ".webp",
	"image/gif":                ".gif",
	"image/bmp":                ".bmp",
	"image/x-ms-bmp":           ".bmp",
	"image/tiff":               ".tiff",
	"image/tif":                ".tif",
	"image/heic":               ".heic",
	"image/heif":               ".heif",
	"image/heic-sequence":      ".heic",
	"image/heif-sequence":      ".heif",
	"image/avif":               ".avif",
	"image/svg+xml":            ".svg",
	"image/x-icon":             ".ico",
	"image/vnd.microsoft.icon": ".ico",
	"image/x-raw":              ".raw",
	"image/x-canon-cr2":        ".cr2",
	"image/x-nikon-nef":        ".nef",
	"image/x-sony-arw":         ".arw",
	"image/x-adobe-dng":        ".dng",

	// VIDEO
	"video/mp4":        ".mp4",
	"video/x-matroska": ".mkv",
	"video/avi":        ".avi",
	"video/x-msvideo":  ".avi",
	"video/quicktime":  ".mov",
	"video/x-ms-wmv":   ".wmv",
	"video/x-flv":      ".flv",
	"video/webm":       ".webm",
	"video/x-m4v":      ".m4v",
	"video/3gpp":       ".3gp",
	"video/3gpp2":      ".3g2",
	"video/mpeg":       ".mpeg",
	"video/mp2t":       ".ts",
	"video/mts":        ".mts",
	"video/m2ts":       ".m2ts",
	"video/dvd":        ".vob",
	"video/x-ms-vob":   ".vob",
	"video/ogg":        ".ogv",

	// AUDIO
	"audio/mpeg":       ".mp3",
	"audio/mp3":        ".mp3",
	"audio/ogg":        ".ogg",
	"audio/opus":       ".opus",
	"audio/mp4":        ".m4a",
	"audio/x-m4a":      ".m4a",
	"audio/wav":        ".wav",
	"audio/x-wav":      ".wav",
	"audio/wave":       ".wav",
	"audio/flac":       ".flac",
	"audio/x-flac":     ".flac",
	"audio/aac":        ".aac",
	"audio/x-aac":      ".aac",
	"audio/x-ms-wma":   ".wma",
	"audio/amr":        ".amr",
	"audio/aiff":       ".aiff",
	"audio/x-aiff":     ".aif",
	"audio/x-caf":      ".caf",
	"audio/midi":       ".mid",
	"audio/x-midi":     ".midi",
	"audio/webm":       ".weba",
	"audio/x-matroska": ".mka",

	// DOCUMENT
	"application/pdf":                                                           ".pdf",
	"application/msword":                                                        ".doc",
	"application/vnd.openxmlformats-officedocument.wordprocessingml.document":   ".docx",
	"application/vnd.ms-excel":                                                  ".xls",
	"application/vnd.openxmlformats-officedocument.spreadsheetml.sheet":         ".xlsx",
	"application/vnd.ms-powerpoint":                                             ".ppt",
	"application/vnd.openxmlformats-officedocument.presentationml.presentation": ".pptx",
	"application/vnd.oasis.opendocument.text":                                   ".odt",
	"application/vnd.oasis.opendocument.spreadsheet":                            ".ods",
	"application/vnd.oasis.opendocument.presentation":                           ".odp",
	"application/rtf":                                                           ".rtf",
	"text/rtf":                                                                  ".rtf",
	"text/plain":                                                                ".txt",
	"text/csv":                                                                  ".csv",
	"text/tab-separated-values":                                                 ".tsv",
	"text/markdown":                                                             ".md",
	"text/x-markdown":                                                           ".md",
	"application/epub+zip":                                                      ".epub",
	"application/x-mobipocket-ebook":                                            ".mobi",
	"application/vnd.ms-xpsdocument":                                            ".xps",
	"application/oxps":                                                          ".oxps",
	"application/vnd.apple.pages":                                               ".pages",
	"application/x-iwork-pages-sffpages":                                        ".pages",
	"application/vnd.apple.numbers":                                             ".numbers",
	"application/x-iwork-numbers-sffnumbers":                                    ".numbers",
	"application/vnd.apple.keynote":                                             ".key",
	"application/x-iwork-keynote-sffkey":                                        ".key",
}

func pickExt(mimeType, filename string) string {
	// 1. Cek dari nama file terlebih dahulu
	if filename != "" {
		if ext := strings.ToLower(strings.TrimSpace(filepath.Ext(filename))); ext != "" {
			if ext == ".jpe" || ext == ".jfif" {
				return ".jpg"
			}
			return ext
		}
	}

	// 2. Cek dari mimeType (handle parameter seperti "; codecs=opus")
	if mimeType != "" {
		rawLower := strings.ToLower(strings.TrimSpace(mimeType))
		clean := strings.TrimSpace(strings.Split(rawLower, ";")[0])

		// Kasus khusus voice note WhatsApp: audio/ogg; codecs=opus
		if clean == "audio/ogg" && strings.Contains(rawLower, "opus") {
			return ".opus"
		}

		if ext, ok := mimeToExt[clean]; ok {
			return ext
		}

		// 3. Fallback ke OS mime database
		if exts, err := mime.ExtensionsByType(clean); err == nil && len(exts) > 0 {
			ext := strings.ToLower(strings.TrimSpace(exts[0]))
			if !strings.HasPrefix(ext, ".") {
				ext = "." + ext
			}
			switch ext {
			case ".jpe", ".jfif":
				return ".jpg"
			case ".oga":
				return ".ogg"
			case ".mpga":
				return ".mp3"
			}
			return ext
		}
	}

	return ""
}

func (b *Bot) TranslateEventMessage(ctx context.Context, evt *events.Message) ms_models.Message {
	msg := ms_models.Message{}
	if evt == nil {
		return msg
	}

	// id dan wa_message_id
	if evt.Info.ID != "" {
		id := b.UserId.String() + "_" + evt.Info.ID
		msg.ID = &id
		msg.WAMessageID = proto.String(evt.Info.ID)
	}

	// chat_jid
	chatJIDStr := ""
	if !evt.Info.Chat.IsEmpty() {
		chatJIDStr = evt.Info.Chat.ToNonAD().String()
		msg.ChatJID = proto.String(chatJIDStr)
	}

	// sender_jid & nomor (JID murni tanpa device)
	if !evt.Info.Sender.IsEmpty() {
		senderJID := evt.Info.Sender.ToNonAD()
		msg.SenderJID = proto.String(senderJID.String())
		if senderJID.Server == types.DefaultUserServer && senderJID.User != "" {
			msg.Nomor = proto.String(senderJID.User)
		}
	}

	// sender_name
	senderName := evt.Info.PushName
	if senderName != "" {
		msg.SenderName = proto.String(senderName)
	}

	// chat_name
	chatName := ""
	if chatJIDStr != "" {
		if u, s := cache.GlobalUsersDataCache.GetData(b.UserId.String()); s == http.StatusOK && u != nil {
			if cn, ok := u.ChatEntities[chatJIDStr]; ok && cn != nil && cn.DisplayName != nil {
				chatName = *cn.DisplayName
			}
		}
	}
	if chatName == "" && !evt.Info.IsGroup {
		chatName = senderName
	}
	if chatName != "" {
		msg.ChatName = proto.String(chatName)
	}

	// is_from_me
	isFromMe := evt.Info.IsFromMe
	msg.IsFromMe = proto.Bool(isFromMe)

	// text & media dari *waE2E.Message (unwrap wrapper protobuf dulu)
	waMsg := unwrapMessage(evt.Message)
	if waMsg == nil {
		msg.IsBotReply = proto.Bool(false)
		msg.HasMedia = proto.Bool(false)
		return msg
	}

	// is_bot_reply: pesan dari akun bot/sendiri yang merupakan balasan (punya StanzaID di ContextInfo)
	isBotReply := isFromMe && hasQuotedContext(waMsg)
	msg.IsBotReply = proto.Bool(isBotReply)

	switch {
	case waMsg.GetConversation() != "":
		msg.Text = proto.String(waMsg.GetConversation())
	case waMsg.GetExtendedTextMessage() != nil:
		if t := waMsg.GetExtendedTextMessage().GetText(); t != "" {
			msg.Text = proto.String(t)
		}
	case waMsg.GetImageMessage() != nil:
		if c := waMsg.GetImageMessage().GetCaption(); c != "" {
			msg.Text = proto.String(c)
		}
	case waMsg.GetVideoMessage() != nil:
		if c := waMsg.GetVideoMessage().GetCaption(); c != "" {
			msg.Text = proto.String(c)
		}
	case waMsg.GetDocumentMessage() != nil:
		if c := waMsg.GetDocumentMessage().GetCaption(); c != "" {
			msg.Text = proto.String(c)
		}
	}

	mediaItems := make([]ms_models.MessageMedia, 0)
	if img := waMsg.GetImageMessage(); img != nil {
		var buf []byte
		if b != nil && b.Client != nil {
			if data, err := b.Client.Download(ctx, img); err != nil {
				log.Printf("[TranslateEventMessage] download IMAGE failed (id=%s): %v", evt.Info.ID, err)
			} else {
				buf = data
			}
		}
		mediaItems = append(mediaItems, buildSimpleMedia("IMAGE", img.GetMimetype(), int64(img.GetFileLength()), "", buf))
	}
	if vid := waMsg.GetVideoMessage(); vid != nil {
		var buf []byte
		if b != nil && b.Client != nil {
			if data, err := b.Client.Download(ctx, vid); err != nil {
				log.Printf("[TranslateEventMessage] download VIDEO failed (id=%s): %v", evt.Info.ID, err)
			} else {
				buf = data
			}
		}
		mediaItems = append(mediaItems, buildSimpleMedia("VIDEO", vid.GetMimetype(), int64(vid.GetFileLength()), "", buf))
	}
	if aud := waMsg.GetAudioMessage(); aud != nil {
		var buf []byte
		if b != nil && b.Client != nil {
			if data, err := b.Client.Download(ctx, aud); err != nil {
				log.Printf("[TranslateEventMessage] download AUDIO failed (id=%s): %v", evt.Info.ID, err)
			} else {
				buf = data
			}
		}
		mediaItems = append(mediaItems, buildSimpleMedia("AUDIO", aud.GetMimetype(), int64(aud.GetFileLength()), "", buf))
	}
	if doc := waMsg.GetDocumentMessage(); doc != nil {
		var buf []byte
		if b != nil && b.Client != nil {
			if data, err := b.Client.Download(ctx, doc); err != nil {
				log.Printf("[TranslateEventMessage] download DOCUMENT failed (id=%s): %v", evt.Info.ID, err)
			} else {
				buf = data
			}
		}
		name := doc.GetFileName()
		if name == "" {
			name = doc.GetTitle()
		}
		mediaItems = append(mediaItems, buildSimpleMedia("DOCUMENT", doc.GetMimetype(), int64(doc.GetFileLength()), name, buf))
	}

	hasMedia := len(mediaItems) > 0
	msg.HasMedia = proto.Bool(hasMedia)
	if hasMedia {
		msg.Media = &mediaItems
	}

	sended := evt.Info.Timestamp.String()
	msg.CreatedAt = &sended

	bot_session := b.IdBotSession.String()
	msg.SessionID = &bot_session

	return msg
}

func buildSimpleMedia(category, mimeType string, sizeBytes int64, filename string, buffer []byte) ms_models.MessageMedia {
	if sizeBytes <= 0 && len(buffer) > 0 {
		sizeBytes = int64(len(buffer))
	}

	m := ms_models.MessageMedia{
		Category:    proto.String(category),
		BufferMedia: buffer,
	}
	if mimeType != "" {
		m.MimeType = proto.String(mimeType)
	}
	if sizeBytes > 0 {
		m.SizeBytes = proto.Int64(sizeBytes)
	}
	if filename != "" {
		m.OriginalFilename = proto.String(filename)
	}
	if ext := pickExt(mimeType, filename); ext != "" {
		m.Extension = proto.String(ext)
	} else {
		log.Printf("[buildSimpleMedia] extension kosong: category=%s mime=%q filename=%q", category, mimeType, filename)
	}
	return m
}

func (b *Bot) IsCanReply() error {
	u, status := cache.GlobalUsersDataCache.GetData(b.UserId.String())
	if status != http.StatusOK {
		return fmt.Errorf("Tak boleh reply")
	}

	settings := u.GetSettings()
	if settings == nil {
		return fmt.Errorf("Tak boleh reply")
	}

	if b.IsUserOnline {
		if settings.ReplyWhenOnline == nil || !*settings.ReplyWhenOnline {
			return fmt.Errorf("Tak boleh reply")
		}
	}

	if settings.AutoReplyEnabled == nil || !*settings.AutoReplyEnabled {
		return fmt.Errorf("Tak boleh reply")
	}

	return nil
}

func IsExclusionFromJID(userID, jid string) error {
	u, status := cache.GlobalUsersDataCache.GetData(userID)
	if status != http.StatusOK || u == nil {
		return fmt.Errorf("Gagal mendapatkan data Exclusion")
	}

	ce := u.GetChatEntities()
	re := u.GetPrivacyExclusions()

	if d, ok := ce[jid]; ok && d != nil {
		if d.Awasi != nil && !*d.Awasi {
			return fmt.Errorf("Jangan diawasi")
		}

		if d.Relation != nil && *d.Relation != "" {
			if _, oks := re[*d.Relation]; oks {
				return fmt.Errorf("Jangan diawasi")
			}
		}
	} else {
		if _, oks := re["UNKNOWN"]; oks {
			return fmt.Errorf("Jangan diawasi")
		}
	}

	return nil // Boleh diawasi
}

func ResolveJID(jid types.JID, isParent bool) (string, string, error) {
	clean := jid.ToNonAD()

	if clean.IsEmpty() || strings.TrimSpace(clean.User) == "" {
		return "", "", fmt.Errorf("jid kosong atau bukan chat valid: %s", jid.String())
	}

	cleanStr := clean.String()

	switch clean.Server {
	case types.DefaultUserServer, types.HiddenUserServer:
		return models_enums.KindContact, cleanStr, nil

	case types.GroupServer:
		if isParent {
			return models_enums.KindCommunity, cleanStr, nil
		}
		return models_enums.KindGroup, cleanStr, nil

	default:
		return "", "", fmt.Errorf("server jid tidak diizinkan (%s): %s", clean.Server, cleanStr)
	}
}

func IsCaptureAllowed(ext string, settings *pg_models.UserSettings) bool {
	if settings == nil {
		return false
	}

	mediaType := helper.GetMediaCategory(ext)
	switch mediaType {
	case "IMAGES":
		return settings.CaptureImages != nil && *settings.CaptureImages
	case "VIDEO":
		return settings.CaptureVideo != nil && *settings.CaptureVideo
	case "AUDIO":
		return settings.CaptureAudio != nil && *settings.CaptureAudio
	case "DOCUMENT":
		return settings.CaptureDocuments != nil && *settings.CaptureDocuments
	default:
		return false
	}
}