package main

import (
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"net/url"
	"os"
	"sort"
	"strconv"
	"strings"
	"sync"

	"github.com/guohuiyuan/music-lib/apple"
	"github.com/guohuiyuan/music-lib/bilibili"
	"github.com/guohuiyuan/music-lib/fivesing"
	"github.com/guohuiyuan/music-lib/jamendo"
	"github.com/guohuiyuan/music-lib/joox"
	"github.com/guohuiyuan/music-lib/kugou"
	"github.com/guohuiyuan/music-lib/kuwo"
	"github.com/guohuiyuan/music-lib/migu"
	"github.com/guohuiyuan/music-lib/model"
	"github.com/guohuiyuan/music-lib/netease"
	"github.com/guohuiyuan/music-lib/provider"
	"github.com/guohuiyuan/music-lib/qianqian"
	"github.com/guohuiyuan/music-lib/qq"
	"github.com/guohuiyuan/music-lib/soda"
	"github.com/guohuiyuan/music-lib/spotify"
)

const version = "2.0.0"

var defaultSources = []string{"kugou", "netease", "qq"}

type sourceFactory func(cookie string) interface{}

var sourceFactories = map[string]sourceFactory{
	"netease":  func(c string) interface{} { return netease.New(c) },
	"qq":       func(c string) interface{} { return qq.New(c) },
	"kugou":    func(c string) interface{} { return kugou.New(c) },
	"kuwo":     func(c string) interface{} { return kuwo.New(c) },
	"migu":     func(c string) interface{} { return migu.New(c) },
	"qianqian": func(c string) interface{} { return qianqian.New(c) },
	"soda":     func(c string) interface{} { return soda.New(c) },
	"fivesing": func(c string) interface{} { return fivesing.New(c) },
	"jamendo":  func(c string) interface{} { return jamendo.New(c) },
	"joox":     func(c string) interface{} { return joox.New(c) },
	"bilibili": func(c string) interface{} { return bilibili.New(c) },
	"apple":    func(c string) interface{} { return apple.New(c) },
	"spotify":  func(c string) interface{} { return spotify.New(c) },
}

var sourceDescriptions = map[string]string{
	"netease": "网易云音乐", "qq": "QQ音乐", "kugou": "酷狗音乐", "kuwo": "酷我音乐",
	"migu": "咪咕音乐", "qianqian": "千千音乐", "soda": "汽水音乐", "fivesing": "5sing",
	"jamendo": "Jamendo", "joox": "JOOX", "bilibili": "Bilibili", "apple": "Apple Music",
	"spotify": "Spotify",
}

func normalizeSource(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	if _, ok := sourceFactories[s]; ok {
		return s
	}
	return ""
}

func resolveCookie(source, cookie string) string {
	if cookie != "" {
		return cookie
	}
	key := "MUSIC_COOKIE_" + strings.ToUpper(strings.ReplaceAll(source, "-", "_"))
	return os.Getenv(key)
}

func getProvider(source, cookie string) (interface{}, error) {
	f, ok := sourceFactories[source]
	if !ok {
		return nil, fmt.Errorf("未知音源: %s", source)
	}
	return f(resolveCookie(source, cookie)), nil
}

func writeOK(w http.ResponseWriter, data interface{}) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	payload := map[string]interface{}{"code": 1}
	if data != nil {
		payload["data"] = data
	}
	_ = json.NewEncoder(w).Encode(payload)
}

func writeFail(w http.ResponseWriter, message string) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	_ = json.NewEncoder(w).Encode(map[string]interface{}{"code": 0, "error": message})
}

func unsupported(w http.ResponseWriter, source, ability string) {
	writeFail(w, fmt.Sprintf("音源 %s 不支持 %s 能力", source, ability))
}

func decodeBody(r *http.Request) map[string]interface{} {
	body := map[string]interface{}{}
	if r.Body != nil {
		_ = json.NewDecoder(r.Body).Decode(&body)
	}
	return body
}

func stringVal(m map[string]interface{}, keys ...string) string {
	for _, k := range keys {
		if v, ok := m[k]; ok && v != nil {
			if s, ok := v.(string); ok && strings.TrimSpace(s) != "" {
				return strings.TrimSpace(s)
			}
		}
	}
	return ""
}

func intVal(m map[string]interface{}, def int, keys ...string) int {
	for _, k := range keys {
		if v, ok := m[k]; ok && v != nil {
			switch n := v.(type) {
			case float64:
				return int(n)
			case json.Number:
				i, _ := n.Int64()
				return int(i)
			case string:
				if i, err := strconv.Atoi(strings.TrimSpace(n)); err == nil {
					return i
				}
			}
		}
	}
	return def
}

func stringList(m map[string]interface{}, key string) []string {
	var out []string
	if raw, ok := m[key]; ok {
		switch arr := raw.(type) {
		case []interface{}:
			for _, item := range arr {
				if s, ok := item.(string); ok {
					out = append(out, s)
				}
			}
		case string:
			for _, s := range strings.Split(arr, ",") {
				out = append(out, s)
			}
		}
	}
	return out
}

func sourceOf(r *http.Request, body map[string]interface{}) string {
	s := stringVal(body, "source")
	if s == "" {
		s = r.URL.Query().Get("source")
	}
	return normalizeSource(s)
}

func cookieOf(r *http.Request, body map[string]interface{}) string {
	c := stringVal(body, "cookie")
	if c == "" {
		c = r.URL.Query().Get("cookie")
	}
	return strings.TrimSpace(c)
}

func songToTrack(s model.Song) map[string]interface{} {
	source := normalizeSource(s.Source)
	if source == "" {
		source = "kugou"
	}
	ext := s.Ext
	if ext == "" {
		ext = "mp3"
	}
	track := map[string]interface{}{
		"song_mid":    source + ":" + s.ID,
		"media_mid":   s.ID,
		"id":          s.ID,
		"title":       s.Name,
		"name":        s.Name,
		"singer_text": s.Artist,
		"artist":      s.Artist,
		"album":       s.Album,
		"album_id":    s.AlbumID,
		"cover":       s.Cover,
		"duration":    s.Duration,
		"size":        s.Size,
		"bitrate":     s.Bitrate,
		"source":      source,
		"ext":         ext,
		"url":         s.URL,
		"link":        s.Link,
		"is_vip":      s.IsVIP,
		"is_invalid":  s.IsInvalid,
	}
	if s.Extra != nil {
		track["extra"] = s.Extra
	}
	return track
}

func tracksOf(songs []model.Song) []map[string]interface{} {
	out := make([]map[string]interface{}, 0, len(songs))
	for _, s := range songs {
		out = append(out, songToTrack(s))
	}
	return out
}

func songFromBody(body map[string]interface{}) model.Song {
	var s model.Song
	s.ID = stringVal(body, "id", "media_mid")
	s.Name = stringVal(body, "name", "title")
	s.Artist = stringVal(body, "artist", "singer_text")
	s.Album = stringVal(body, "album")
	s.AlbumID = stringVal(body, "album_id")
	s.Cover = stringVal(body, "cover")
	s.Ext = stringVal(body, "ext")
	s.Link = stringVal(body, "link")
	s.Source = normalizeSource(stringVal(body, "source"))
	s.Duration = intVal(body, 0, "duration")
	if raw, ok := body["extra"]; ok {
		if m, ok := raw.(map[string]interface{}); ok {
			extra := make(map[string]string, len(m))
			for k, v := range m {
				if str, ok := v.(string); ok {
					extra[k] = str
				} else {
					extra[k] = fmt.Sprint(v)
				}
			}
			s.Extra = extra
		}
	}
	if mid := stringVal(body, "song_mid"); mid != "" {
		src, id := splitSongMid(mid, s.ID)
		if s.Source == "" {
			s.Source = src
		}
		if s.ID == "" {
			s.ID = id
		}
	}
	if s.Source == "" {
		s.Source = defaultSources[0]
	}
	return s
}

func splitSongMid(songMid, mediaMid string) (source, id string) {
	songMid = strings.TrimSpace(songMid)
	if i := strings.Index(songMid, ":"); i > 0 {
		source = normalizeSource(songMid[:i])
		id = strings.TrimSpace(songMid[i+1:])
	}
	if id == "" {
		id = strings.TrimSpace(mediaMid)
	}
	if id == "" {
		id = songMid
	}
	if source == "" && len(defaultSources) > 0 {
		source = defaultSources[0]
	}
	return source, id
}

func playlistToObj(p model.Playlist) map[string]interface{} {
	obj := map[string]interface{}{
		"id": p.ID, "name": p.Name, "cover": p.Cover, "track_count": p.TrackCount,
		"play_count": p.PlayCount, "creator": p.Creator, "description": p.Description,
		"source": p.Source, "link": p.Link,
	}
	if p.Extra != nil {
		obj["extra"] = p.Extra
	}
	return obj
}

func playlistsOf(items []model.Playlist) []map[string]interface{} {
	out := make([]map[string]interface{}, 0, len(items))
	for _, p := range items {
		out = append(out, playlistToObj(p))
	}
	return out
}

func topListToObj(t model.TopList) map[string]interface{} {
	obj := map[string]interface{}{
		"id": t.ID, "name": t.Name, "cover": t.Cover, "description": t.Description,
		"update_frequency": t.UpdateFrequency, "track_count": t.TrackCount,
		"play_count": t.PlayCount, "source": t.Source, "link": t.Link,
	}
	if t.Extra != nil {
		obj["extra"] = t.Extra
	}
	return obj
}

func categoriesOf(items []model.PlaylistCategory) []map[string]interface{} {
	out := make([]map[string]interface{}, 0, len(items))
	for _, c := range items {
		obj := map[string]interface{}{"id": c.ID, "name": c.Name, "group": c.Group,
			"source": c.Source, "count": c.Count, "hot": c.Hot}
		if c.Extra != nil {
			obj["extra"] = c.Extra
		}
		out = append(out, obj)
	}
	return out
}

func qualitiesOf(items []model.AudioQualityOption) []map[string]interface{} {
	out := make([]map[string]interface{}, 0, len(items))
	for _, q := range items {
		out = append(out, map[string]interface{}{
			"value": q.Value, "label": q.Label, "format": q.Format,
			"bitrate": q.Bitrate, "vip": q.VIP,
		})
	}
	return out
}

func capabilitiesOf(inst interface{}) map[string]bool {
	c := map[string]bool{}
	_, c["search"] = inst.(provider.SongSearcher)
	_, c["parse"] = inst.(provider.SongParser)
	_, c["download"] = inst.(provider.SongDownloader)
	_, c["quality"] = inst.(provider.AudioQualityProvider)
	_, c["lyric"] = inst.(provider.LyricProvider)
	_, c["album"] = inst.(provider.AlbumProvider)
	_, c["playlist"] = inst.(provider.PlaylistProvider)
	_, c["recommend"] = inst.(provider.RecommendedPlaylistProvider)
	_, c["toplist"] = inst.(provider.TopListProvider)
	_, c["hot"] = inst.(provider.HotSongProvider)
	_, c["category"] = inst.(provider.PlaylistCategoryProvider)
	_, c["user_playlist"] = inst.(provider.UserPlaylistProvider)
	_, c["qr_login"] = inst.(provider.QRLoginProvider)
	return c
}

func handleHealth(w http.ResponseWriter, _ *http.Request) {
	names := make([]string, 0, len(sourceFactories))
	for name := range sourceFactories {
		names = append(names, name)
	}
	sort.Strings(names)
	writeOK(w, map[string]interface{}{
		"ok": true, "version": version, "backend": "music-lib",
		"sources": names, "defaults": defaultSources,
	})
}

func handleSources(w http.ResponseWriter, _ *http.Request) {
	names := make([]string, 0, len(sourceFactories))
	for name := range sourceFactories {
		names = append(names, name)
	}
	sort.Strings(names)
	type sourceInfo struct {
		Source       string          `json:"source"`
		Name         string          `json:"name"`
		Capabilities map[string]bool `json:"capabilities"`
	}
	list := make([]sourceInfo, 0, len(names))
	for _, name := range names {
		inst := sourceFactories[name]("")
		list = append(list, sourceInfo{name, sourceDescriptions[name], capabilitiesOf(inst)})
	}
	writeOK(w, map[string]interface{}{"sources": list, "defaults": defaultSources})
}

func handleSearch(w http.ResponseWriter, r *http.Request) {
	body := decodeBody(r)
	keyword := stringVal(body, "keyword", "key", "q")
	if keyword == "" {
		keyword = strings.TrimSpace(r.URL.Query().Get("q"))
	}
	if keyword == "" {
		writeFail(w, "缺少 keyword")
		return
	}
	sources := stringList(body, "sources")
	if len(sources) == 0 {
		for _, s := range r.URL.Query()["sources"] {
			sources = append(sources, s)
		}
	}
	if len(sources) == 0 {
		if s := normalizeSource(r.URL.Query().Get("source")); s != "" {
			sources = []string{s}
		}
	}
	if len(sources) == 0 {
		sources = defaultSources
	}
	pageSize := intVal(body, 30, "page_size", "limit")
	if pageSize <= 0 || pageSize > 100 {
		pageSize = 30
	}
	page := intVal(body, 1, "page")
	if page <= 0 {
		page = 1
	}
	cookie := cookieOf(r, body)

	type result struct {
		source string
		songs  []model.Song
		err    error
	}
	valid := make([]string, 0, len(sources))
	for _, raw := range sources {
		if s := normalizeSource(raw); s != "" {
			valid = append(valid, s)
		}
	}
	results := make([]result, len(valid))
	var wg sync.WaitGroup
	for i, src := range valid {
		wg.Add(1)
		go func(i int, src string) {
			defer wg.Done()
			inst, err := getProvider(src, cookie)
			if err != nil {
				results[i] = result{source: src, err: err}
				return
			}
			sp, ok := inst.(provider.SongSearcher)
			if !ok {
				results[i] = result{source: src, err: fmt.Errorf("不支持搜索")}
				return
			}
			songs, err := sp.Search(keyword)
			results[i] = result{source: src, songs: songs, err: err}
		}(i, src)
	}
	wg.Wait()

	tracks := make([]map[string]interface{}, 0, pageSize)
	failures := map[string]string{}
	for _, res := range results {
		if res.err != nil {
			failures[res.source] = res.err.Error()
			continue
		}
		for _, s := range res.songs {
			tracks = append(tracks, songToTrack(s))
		}
	}

	start := (page - 1) * pageSize
	if start > len(tracks) {
		start = len(tracks)
	}
	end := start + pageSize
	if end > len(tracks) {
		end = len(tracks)
	}
	writeOK(w, map[string]interface{}{
		"songs": tracks[start:end], "total": len(tracks), "page": page,
		"page_size": pageSize, "sources": valid, "failures": failures,
	})
}

func handleSongParse(w http.ResponseWriter, r *http.Request) {
	body := decodeBody(r)
	link := stringVal(body, "link", "url")
	if link == "" {
		writeFail(w, "缺少 link")
		return
	}
	source := sourceOf(r, body)
	if source == "" {
		writeFail(w, "缺少 source")
		return
	}
	inst, err := getProvider(source, cookieOf(r, body))
	if err != nil {
		writeFail(w, err.Error())
		return
	}
	p, ok := inst.(provider.SongParser)
	if !ok {
		unsupported(w, source, "歌曲解析")
		return
	}
	song, err := p.Parse(link)
	if err != nil {
		writeFail(w, "解析失败: "+err.Error())
		return
	}
	writeOK(w, songToTrack(*song))
}

func resolveURL(inst interface{}, s model.Song, quality string) (string, error) {
	if quality != "" {
		if q, ok := inst.(provider.AudioQualityProvider); ok {
			return q.GetDownloadURLWithQuality(&s, quality)
		}
	}
	d, ok := inst.(provider.SongDownloader)
	if !ok {
		return "", fmt.Errorf("不支持取链")
	}
	return d.GetDownloadURL(&s)
}

func handleSongURL(w http.ResponseWriter, r *http.Request) {
	body := decodeBody(r)
	s := songFromBody(body)
	quality := stringVal(body, "quality")
	if quality == "" {
		quality = r.URL.Query().Get("quality")
	}
	inst, err := getProvider(s.Source, cookieOf(r, body))
	if err != nil {
		writeFail(w, err.Error())
		return
	}
	u, err := resolveURL(inst, s, quality)
	if err != nil || strings.TrimSpace(u) == "" {
		msg := "未取到播放地址"
		if err != nil {
			msg = err.Error()
		}
		writeOK(w, map[string]interface{}{
			"has_url": false, "play_url": "", "quality": quality,
			"source": s.Source, "reason": msg,
		})
		return
	}
	writeOK(w, map[string]interface{}{
		"has_url": true, "play_url": u, "quality": quality, "source": s.Source,
	})
}

func handleSongURLMulti(w http.ResponseWriter, r *http.Request) {
	body := decodeBody(r)
	s := songFromBody(body)
	qualities := stringList(body, "qualities")
	if len(qualities) == 0 {
		qualities = []string{"128", "320", "flac"}
	}
	inst, err := getProvider(s.Source, cookieOf(r, body))
	if err != nil {
		writeFail(w, err.Error())
		return
	}
	urls := make([]map[string]interface{}, 0, len(qualities))
	for _, q := range qualities {
		u, err := resolveURL(inst, s, q)
		item := map[string]interface{}{"quality": q, "source": s.Source,
			"has_url": err == nil && strings.TrimSpace(u) != "", "play_url": u}
		if err != nil {
			item["reason"] = err.Error()
		}
		urls = append(urls, item)
	}
	writeOK(w, map[string]interface{}{"urls": urls})
}

func handleSongQualities(w http.ResponseWriter, r *http.Request) {
	source := normalizeSource(r.URL.Query().Get("source"))
	if source == "" {
		writeFail(w, "缺少 source")
		return
	}
	inst, err := getProvider(source, r.URL.Query().Get("cookie"))
	if err != nil {
		writeFail(w, err.Error())
		return
	}
	q, ok := inst.(provider.AudioQualityProvider)
	if !ok {
		unsupported(w, source, "音质档位")
		return
	}
	opts, err := q.AvailableQualityOptions()
	if err != nil {
		writeFail(w, "获取音质档位失败: "+err.Error())
		return
	}
	writeOK(w, map[string]interface{}{"source": source, "qualities": qualitiesOf(opts)})
}

func lyricOf(inst interface{}, s model.Song) (string, error) {
	p, ok := inst.(provider.LyricProvider)
	if !ok {
		return "", fmt.Errorf("不支持歌词")
	}
	return p.GetLyrics(&s)
}

func handleLyric(w http.ResponseWriter, r *http.Request) {
	body := decodeBody(r)
	raw := stringVal(body, "song_mid", "id")
	var s model.Song
	if raw != "" {
		src, id := splitSongMid(raw, stringVal(body, "media_mid"))
		s = model.Song{ID: id, Source: src}
		if extra, ok := body["extra"].(map[string]interface{}); ok {
			m := map[string]string{}
			for k, v := range extra {
				m[k] = fmt.Sprint(v)
			}
			s.Extra = m
		}
	} else {
		s = songFromBody(body)
	}
	if r.Method == http.MethodGet {
		seg := strings.TrimPrefix(r.URL.Path, "/audio/lyric/")
		if seg == "" {
			seg = strings.TrimPrefix(r.URL.Path, "/api/song/lyric/")
		}
		seg, _ = url.PathUnescape(seg)
		if seg != "" {
			src, id := splitSongMid(seg, "")
			s = model.Song{ID: id, Source: src}
		}
	}
	if s.ID == "" {
		writeFail(w, "缺少 song_mid")
		return
	}
	inst, err := getProvider(s.Source, cookieOf(r, body))
	if err != nil {
		writeFail(w, err.Error())
		return
	}
	text, err := lyricOf(inst, s)
	if err != nil || strings.TrimSpace(text) == "" {
		writeOK(w, map[string]interface{}{"song_mid": s.Source + ":" + s.ID, "lyric": "", "trans": ""})
		return
	}
	writeOK(w, map[string]interface{}{"song_mid": s.Source + ":" + s.ID, "lyric": text, "trans": ""})
}

func handleToplists(w http.ResponseWriter, r *http.Request) {
	source := normalizeSource(r.URL.Query().Get("source"))
	if source == "" {
		writeFail(w, "缺少 source")
		return
	}
	inst, err := getProvider(source, r.URL.Query().Get("cookie"))
	if err != nil {
		writeFail(w, err.Error())
		return
	}
	p, ok := inst.(provider.TopListProvider)
	if !ok {
		unsupported(w, source, "榜单")
		return
	}
	lists, err := p.GetTopLists()
	if err != nil {
		writeFail(w, "获取榜单失败: "+err.Error())
		return
	}
	out := make([]map[string]interface{}, 0, len(lists))
	for _, t := range lists {
		out = append(out, topListToObj(t))
	}
	writeOK(w, map[string]interface{}{"source": source, "toplists": out})
}

func handleToplistSongs(w http.ResponseWriter, r *http.Request) {
	body := decodeBody(r)
	source := sourceOf(r, body)
	if source == "" {
		writeFail(w, "缺少 source")
		return
	}
	id := stringVal(body, "top_list_id", "top_id", "id")
	if id == "" {
		id = r.URL.Query().Get("top_list_id")
	}
	if id == "" {
		writeFail(w, "缺少 top_list_id")
		return
	}
	inst, err := getProvider(source, cookieOf(r, body))
	if err != nil {
		writeFail(w, err.Error())
		return
	}
	p, ok := inst.(provider.TopListProvider)
	if !ok {
		unsupported(w, source, "榜单歌曲")
		return
	}
	songs, err := p.GetTopListSongs(id)
	if err != nil {
		writeFail(w, "获取榜单歌曲失败: "+err.Error())
		return
	}
	writeOK(w, map[string]interface{}{"source": source, "top_list_id": id, "songs": tracksOf(songs)})
}

func handleHot(w http.ResponseWriter, r *http.Request) {
	limit := 30
	if v := r.URL.Query().Get("limit"); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 {
			limit = n
		}
	}
	source := normalizeSource(r.URL.Query().Get("source"))
	if source == "" {
		source = defaultSources[0]
	}
	inst, err := getProvider(source, r.URL.Query().Get("cookie"))
	if err != nil {
		writeFail(w, err.Error())
		return
	}
	p, ok := inst.(provider.HotSongProvider)
	if !ok {
		unsupported(w, source, "热门单曲")
		return
	}
	songs, err := p.GetHotSongs(limit)
	if err != nil {
		writeFail(w, "获取热门歌曲失败: "+err.Error())
		return
	}
	writeOK(w, map[string]interface{}{"source": source, "songs": tracksOf(songs)})
}

func handleAlbumSearch(w http.ResponseWriter, r *http.Request) {
	body := decodeBody(r)
	keyword := stringVal(body, "keyword", "key", "q")
	if keyword == "" {
		writeFail(w, "缺少 keyword")
		return
	}
	source := sourceOf(r, body)
	if source == "" {
		writeFail(w, "缺少 source")
		return
	}
	inst, err := getProvider(source, cookieOf(r, body))
	if err != nil {
		writeFail(w, err.Error())
		return
	}
	p, ok := inst.(provider.AlbumProvider)
	if !ok {
		unsupported(w, source, "专辑搜索")
		return
	}
	albums, err := p.SearchAlbum(keyword)
	if err != nil {
		writeFail(w, "搜索专辑失败: "+err.Error())
		return
	}
	writeOK(w, map[string]interface{}{"source": source, "albums": playlistsOf(albums)})
}

func handleAlbumSongs(w http.ResponseWriter, r *http.Request) {
	body := decodeBody(r)
	source := sourceOf(r, body)
	id := stringVal(body, "album_id", "id")
	if id == "" {
		id = r.URL.Query().Get("album_id")
	}
	if source == "" || id == "" {
		writeFail(w, "缺少 source 或 album_id")
		return
	}
	inst, err := getProvider(source, cookieOf(r, body))
	if err != nil {
		writeFail(w, err.Error())
		return
	}
	p, ok := inst.(provider.AlbumProvider)
	if !ok {
		unsupported(w, source, "专辑歌曲")
		return
	}
	songs, err := p.GetAlbumSongs(id)
	if err != nil {
		writeFail(w, "获取专辑歌曲失败: "+err.Error())
		return
	}
	writeOK(w, map[string]interface{}{"source": source, "album_id": id, "songs": tracksOf(songs)})
}

func handleAlbumParse(w http.ResponseWriter, r *http.Request) {
	body := decodeBody(r)
	link := stringVal(body, "link", "url")
	source := sourceOf(r, body)
	if link == "" || source == "" {
		writeFail(w, "缺少 link 或 source")
		return
	}
	inst, err := getProvider(source, cookieOf(r, body))
	if err != nil {
		writeFail(w, err.Error())
		return
	}
	p, ok := inst.(provider.AlbumProvider)
	if !ok {
		unsupported(w, source, "专辑解析")
		return
	}
	album, songs, err := p.ParseAlbum(link)
	if err != nil {
		writeFail(w, "解析专辑失败: "+err.Error())
		return
	}
	writeOK(w, map[string]interface{}{"album": playlistToObj(*album), "songs": tracksOf(songs)})
}

func handlePlaylistSearch(w http.ResponseWriter, r *http.Request) {
	body := decodeBody(r)
	keyword := stringVal(body, "keyword", "key", "q")
	if keyword == "" {
		writeFail(w, "缺少 keyword")
		return
	}
	source := sourceOf(r, body)
	if source == "" {
		writeFail(w, "缺少 source")
		return
	}
	inst, err := getProvider(source, cookieOf(r, body))
	if err != nil {
		writeFail(w, err.Error())
		return
	}
	p, ok := inst.(provider.PlaylistProvider)
	if !ok {
		unsupported(w, source, "歌单搜索")
		return
	}
	lists, err := p.SearchPlaylist(keyword)
	if err != nil {
		writeFail(w, "搜索歌单失败: "+err.Error())
		return
	}
	writeOK(w, map[string]interface{}{"source": source, "playlists": playlistsOf(lists)})
}

func handlePlaylistSongs(w http.ResponseWriter, r *http.Request) {
	body := decodeBody(r)
	source := sourceOf(r, body)
	id := stringVal(body, "playlist_id", "id")
	if id == "" {
		id = r.URL.Query().Get("playlist_id")
	}
	if source == "" || id == "" {
		writeFail(w, "缺少 source 或 playlist_id")
		return
	}
	inst, err := getProvider(source, cookieOf(r, body))
	if err != nil {
		writeFail(w, err.Error())
		return
	}
	p, ok := inst.(provider.PlaylistProvider)
	if !ok {
		unsupported(w, source, "歌单歌曲")
		return
	}
	songs, err := p.GetPlaylistSongs(id)
	if err != nil {
		writeFail(w, "获取歌单歌曲失败: "+err.Error())
		return
	}
	writeOK(w, map[string]interface{}{"source": source, "playlist_id": id, "songs": tracksOf(songs)})
}

func handlePlaylistParse(w http.ResponseWriter, r *http.Request) {
	body := decodeBody(r)
	link := stringVal(body, "link", "url")
	source := sourceOf(r, body)
	if link == "" || source == "" {
		writeFail(w, "缺少 link 或 source")
		return
	}
	inst, err := getProvider(source, cookieOf(r, body))
	if err != nil {
		writeFail(w, err.Error())
		return
	}
	p, ok := inst.(provider.PlaylistProvider)
	if !ok {
		unsupported(w, source, "歌单解析")
		return
	}
	playlist, songs, err := p.ParsePlaylist(link)
	if err != nil {
		writeFail(w, "解析歌单失败: "+err.Error())
		return
	}
	writeOK(w, map[string]interface{}{"playlist": playlistToObj(*playlist), "songs": tracksOf(songs)})
}

func handleRecommend(w http.ResponseWriter, r *http.Request) {
	source := normalizeSource(r.URL.Query().Get("source"))
	if source == "" {
		writeFail(w, "缺少 source")
		return
	}
	inst, err := getProvider(source, r.URL.Query().Get("cookie"))
	if err != nil {
		writeFail(w, err.Error())
		return
	}
	p, ok := inst.(provider.RecommendedPlaylistProvider)
	if !ok {
		unsupported(w, source, "推荐歌单")
		return
	}
	lists, err := p.GetRecommendedPlaylists()
	if err != nil {
		writeFail(w, "获取推荐歌单失败: "+err.Error())
		return
	}
	writeOK(w, map[string]interface{}{"source": source, "playlists": playlistsOf(lists)})
}

func handleCategories(w http.ResponseWriter, r *http.Request) {
	source := normalizeSource(r.URL.Query().Get("source"))
	if source == "" {
		writeFail(w, "缺少 source")
		return
	}
	inst, err := getProvider(source, r.URL.Query().Get("cookie"))
	if err != nil {
		writeFail(w, err.Error())
		return
	}
	p, ok := inst.(provider.PlaylistCategoryProvider)
	if !ok {
		unsupported(w, source, "歌单分类")
		return
	}
	cats, err := p.GetPlaylistCategories()
	if err != nil {
		writeFail(w, "获取歌单分类失败: "+err.Error())
		return
	}
	writeOK(w, map[string]interface{}{"source": source, "categories": categoriesOf(cats)})
}

func handleCategoryPlaylists(w http.ResponseWriter, r *http.Request) {
	body := decodeBody(r)
	source := sourceOf(r, body)
	id := stringVal(body, "category_id", "id")
	if id == "" {
		id = r.URL.Query().Get("category_id")
	}
	if source == "" || id == "" {
		writeFail(w, "缺少 source 或 category_id")
		return
	}
	page := intVal(body, 1, "page")
	if page <= 0 {
		page = 1
	}
	limit := intVal(body, 20, "limit", "page_size")
	if limit <= 0 || limit > 100 {
		limit = 20
	}
	inst, err := getProvider(source, cookieOf(r, body))
	if err != nil {
		writeFail(w, err.Error())
		return
	}
	p, ok := inst.(provider.PlaylistCategoryProvider)
	if !ok {
		unsupported(w, source, "分类歌单")
		return
	}
	lists, err := p.GetCategoryPlaylists(id, page, limit)
	if err != nil {
		writeFail(w, "获取分类歌单失败: "+err.Error())
		return
	}
	writeOK(w, map[string]interface{}{"source": source, "category_id": id, "page": page, "playlists": playlistsOf(lists)})
}

func handleUserPlaylists(w http.ResponseWriter, r *http.Request) {
	body := decodeBody(r)
	source := sourceOf(r, body)
	if source == "" {
		writeFail(w, "缺少 source")
		return
	}
	page := intVal(body, 1, "page")
	if page <= 0 {
		page = 1
	}
	limit := intVal(body, 20, "limit", "page_size")
	if limit <= 0 || limit > 100 {
		limit = 20
	}
	inst, err := getProvider(source, cookieOf(r, body))
	if err != nil {
		writeFail(w, err.Error())
		return
	}
	p, ok := inst.(provider.UserPlaylistProvider)
	if !ok {
		unsupported(w, source, "个人歌单")
		return
	}
	lists, err := p.GetUserPlaylists(page, limit)
	if err != nil {
		writeFail(w, "获取个人歌单失败（需要有效 Cookie）: "+err.Error())
		return
	}
	writeOK(w, map[string]interface{}{"source": source, "page": page, "playlists": playlistsOf(lists)})
}

func handleQRCreate(w http.ResponseWriter, r *http.Request) {
	body := decodeBody(r)
	source := sourceOf(r, body)
	if source == "" {
		writeFail(w, "缺少 source")
		return
	}
	loginType := stringVal(body, "type")

	if source == "qq" && loginType == "wx" {
		sess, err := qq.CreateWXQRLogin()
		if err != nil {
			writeFail(w, "创建微信扫码失败: "+err.Error())
			return
		}
		writeOK(w, sess)
		return
	}
	inst, err := getProvider(source, cookieOf(r, body))
	if err != nil {
		writeFail(w, err.Error())
		return
	}
	p, ok := inst.(provider.QRLoginProvider)
	if !ok {
		unsupported(w, source, "扫码登录")
		return
	}
	sess, err := p.CreateQRLogin()
	if err != nil {
		writeFail(w, "创建扫码登录失败: "+err.Error())
		return
	}
	writeOK(w, sess)
}

func handleQRCheck(w http.ResponseWriter, r *http.Request) {
	body := decodeBody(r)
	source := sourceOf(r, body)
	key := stringVal(body, "key", "unikey")
	if key == "" {
		key = r.URL.Query().Get("key")
	}
	if source == "" || key == "" {
		writeFail(w, "缺少 source 或 key")
		return
	}
	loginType := stringVal(body, "type")
	if source == "qq" && loginType == "wx" {
		res, err := qq.CheckWXQRLogin(key)
		if err != nil {
			writeFail(w, "检查微信扫码失败: "+err.Error())
			return
		}
		writeOK(w, res)
		return
	}
	inst, err := getProvider(source, cookieOf(r, body))
	if err != nil {
		writeFail(w, err.Error())
		return
	}
	p, ok := inst.(provider.QRLoginProvider)
	if !ok {
		unsupported(w, source, "扫码登录")
		return
	}
	res, err := p.CheckQRLogin(key)
	if err != nil {
		writeFail(w, "检查扫码状态失败: "+err.Error())
		return
	}
	writeOK(w, res)
}

func handleLegacyToplist(w http.ResponseWriter, r *http.Request) {

	source := normalizeSource(r.URL.Query().Get("source"))
	if source == "" {
		source = "qq"
	}
	num := 50
	if v := r.URL.Query().Get("num"); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 {
			num = n
		}
	}
	inst, err := getProvider(source, "")
	if err != nil {
		writeFail(w, err.Error())
		return
	}
	if p, ok := inst.(provider.HotSongProvider); ok {
		songs, err := p.GetHotSongs(num)
		if err == nil {
			writeOK(w, map[string]interface{}{"songs": tracksOf(songs)})
			return
		}
	}
	if p, ok := inst.(provider.TopListProvider); ok {
		id := r.URL.Query().Get("top_id")
		if id == "" {
			id = "26"
		}
		songs, err := p.GetTopListSongs(id)
		if err == nil {
			writeOK(w, map[string]interface{}{"songs": tracksOf(songs)})
			return
		}
	}
	writeFail(w, "获取排行榜失败")
}

func route(h func(http.ResponseWriter, *http.Request)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Access-Control-Allow-Origin", "*")
		w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Cookie")
		w.Header().Set("Access-Control-Allow-Methods", "GET, POST, OPTIONS")
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		h(w, r)
	}
}

func main() {
	addr := os.Getenv("MUSIC_BACKEND_ADDR")
	if addr == "" {
		addr = "127.0.0.1:18090"
	}
	if raw := os.Getenv("MUSIC_BACKEND_SOURCES"); raw != "" {
		var list []string
		for _, s := range strings.Split(raw, ",") {
			if n := normalizeSource(s); n != "" {
				list = append(list, n)
			}
		}
		if len(list) > 0 {
			defaultSources = list
		}
	}

	mux := http.NewServeMux()

	mux.HandleFunc("/health", route(handleHealth))
	mux.HandleFunc("/api/sources", route(handleSources))

	mux.HandleFunc("/api/search", route(handleSearch))

	mux.HandleFunc("/api/song/parse", route(handleSongParse))
	mux.HandleFunc("/api/song/url", route(handleSongURL))
	mux.HandleFunc("/api/song/url/quality", route(handleSongURL))
	mux.HandleFunc("/api/song/qualities", route(handleSongQualities))
	mux.HandleFunc("/api/song/lyric", route(handleLyric))
	mux.HandleFunc("/api/song/lyric/", route(handleLyric))

	mux.HandleFunc("/api/toplists", route(handleToplists))
	mux.HandleFunc("/api/toplist/songs", route(handleToplistSongs))
	mux.HandleFunc("/api/hot", route(handleHot))

	mux.HandleFunc("/api/album/search", route(handleAlbumSearch))
	mux.HandleFunc("/api/album/songs", route(handleAlbumSongs))
	mux.HandleFunc("/api/album/parse", route(handleAlbumParse))

	mux.HandleFunc("/api/playlist/search", route(handlePlaylistSearch))
	mux.HandleFunc("/api/playlist/songs", route(handlePlaylistSongs))
	mux.HandleFunc("/api/playlist/parse", route(handlePlaylistParse))
	mux.HandleFunc("/api/playlist/recommend", route(handleRecommend))
	mux.HandleFunc("/api/playlist/categories", route(handleCategories))
	mux.HandleFunc("/api/playlist/category", route(handleCategoryPlaylists))
	mux.HandleFunc("/api/playlist/user", route(handleUserPlaylists))

	mux.HandleFunc("/api/login/qr/create", route(handleQRCreate))
	mux.HandleFunc("/api/login/qr/check", route(handleQRCheck))

	mux.HandleFunc("/audio/hot", route(handleHot))
	mux.HandleFunc("/audio/toplist", route(handleLegacyToplist))
	mux.HandleFunc("/audio/search", route(handleSearch))
	mux.HandleFunc("/audio/song/url", route(handleSongURL))
	mux.HandleFunc("/audio/song/url/multi", route(handleSongURLMulti))
	mux.HandleFunc("/audio/lyric/", route(handleLyric))

	log.Printf("music-backend v%s (music-lib) listening on %s sources=%v", version, addr, defaultSources)
	server := &http.Server{Addr: addr, Handler: mux}
	if err := server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		fmt.Fprintln(os.Stderr, "server error:", err)
		os.Exit(1)
	}
}
