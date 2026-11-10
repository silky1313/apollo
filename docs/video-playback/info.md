# 入参

```
collection: 集合名词
path: 集合内部的相对path
clientID: 用户请求id，用于标识一组请求，请求
```

# 响应参数

```go
type Versions struct {
	Info        int32 `json:"info"`  // info的整体版本
	Extract     int32 `json:"extract"` // 内嵌字幕和附件的版本
	Keyframes   int32 `json:"keyframes"` // 关键帧版本
}

type MediaInfoResult struct {
	Collection string `json:"collection"`
	Path       string `json:"path"`
	// The sha1 of the video file.
	Sha string `json:"sha"`
	/// The extension currently used to store this video file
	Extension string `json:"extension"`
	/// The whole mimetype (defined as the RFC 6381). ex: `video/mp4; codecs=\"avc1.640028, mp4a.40.2\"`
	MimeCodec *string `json:"mimeCodec"`
	/// The file size of the video file.
	Size int64 `json:"size"`
	/// The length of the media in seconds.
	Duration float64 `json:"duration"`
	/// The container of the video file of this episode.外层封装，如 MKV、MP4
	Container *string `json:"container"`
	/// Version of the metadata. This can be used to invalidate older metadata from db if the extraction code has changed.
	Versions Versions `json:"versions"`

	/// The list of videos if there are multiples.
	Videos []Video `json:"videos"`
	/// The list of audio tracks.
	Audios []Audio `json:"audios"`
	/// The list of subtitles tracks.
	Subtitles []Subtitle `json:"subtitles"`
	/// The list of fonts that can be used to display subtitles.
	Fonts []string `json:"fonts"`
	/// The list of chapters. See Chapter for more information.
	Chapters []Chapter `json:"chapters"`

	/// lock used to read/set keyframes of video/audio
	lock sync.Mutex `json:"-"`
}

type Video struct {
	/// The index of this track on the media.
	Index uint32 `json:"index"`
	/// The title of the stream.
	Title *string `json:"title"`
	/// The language of this stream (as a ISO-639-2 language code)
	Language *string `json:"language"`
	/// The human readable codec name. Codec：轨道编码，如 H.264、HEVC、AAC
	Codec string `json:"codec"`
	/// The codec of this stream (defined as the RFC 6381). MimeCodec：给播放器使用的标准描述，参考MediaInfo的MimeCodec的注释
	MimeCodec *string `json:"mimeCodec"`
	/// The width of the video stream
	Width uint32 `json:"width"`
	/// The height of the video stream
	Height uint32 `json:"height"`
	/// The average bitrate of the video in bytes/s
	Bitrate uint32 `json:"bitrate"`
	/// Is this stream the default one of it's type?
	IsDefault bool `json:"isDefault"`

    /// Keyframes of this video
	Keyframes *Keyframe `json:"-"`
}

type Audio struct {
	/// The index of this track on the media.
	Index uint32 `json:"index"`
	/// The title of the stream.
	Title *string `json:"title"`
	/// The language of this stream (as a IETF-BCP-47 language code)
	Language *string `json:"language"`
	/// The human readable codec name.
	Codec string `json:"codec"`
	/// The codec of this stream (defined as the RFC 6381).
	MimeCodec *string `json:"mimeCodec"`
	/// The number of channels that stream has.
	Channels int `json:"channels"`
	/// The average bitrate of the audio in bytes/s
	Bitrate uint32 `json:"bitrate"`
	/// Is this stream the default one of it's type?
	IsDefault bool `json:"isDefault"`

    /// Keyframes of this video
	Keyframes *Keyframe `json:"-"`
}

type Subtitle struct {
	/// The index of this track on the media.
	Index *uint32 `json:"index"`
	/// The title of the stream.
	Title *string `json:"title"`
	/// The language of this stream (as a IETF-BCP-47 language code)
	Language *string `json:"language"`
	/// The codec of this stream.
	Codec string `json:"codec"`
	/// The extension for the codec.
	Extension *string `json:"extension"`
	/// Is this stream the default one of it's type?
	IsDefault bool `json:"isDefault"`
	/// Is this stream tagged as forced?
	IsForced bool `json:"isForced"`
	/// Is this stream tagged as hearing impaired?
	IsHearingImpaired bool `json:"isHearingImpaired"`
	/// Is this an external subtitle (as in stored in a different file)
	IsExternal bool `json:"isExternal"`
	/// Where the subtitle is stored (null if stored inside the video)
	Path *string `json:"path"`
	/// The link to access this subtitle.
	Link *string `json:"link"`

    /// Keyframes of this video
	Keyframes *Keyframe `json:"-"`
}

// 章节，比如说跳过片头片尾啥的，就是通过这个实现
type Chapter struct {
	/// The start time of the chapter (in second from the start of the episode).
	StartTime float32 `json:"startTime"`
	/// The end time of the chapter (in second from the start of the episode).
	EndTime float32 `json:"endTime"`
	/// The name of this chapter. This should be a human-readable name that could be presented to the user.
	Name string `json:"name"`
	/// The type value is used to mark special chapters (opening/credits...)
	Type MediaChapterTypeResult `json:"type"`
}

type MediaChapterTypeResult string

const (
	MediaChapterContent MediaChapterTypeResult = "content"
	MediaChapterRecap   MediaChapterTypeResult = "recap"
	MediaChapterIntro   MediaChapterTypeResult = "intro"
	MediaChapterCredits MediaChapterTypeResult = "credits"
	MediaChapterPreview MediaChapterTypeResult = "preview"
)
```

# 整体流程

- 进入handler，请求service playback.GetMediaInfo(ctx, collection, path, sha), sha值由handler计算
- GetMediaInfo逻辑，如果media_info存在collectionid + path + sha值的数据，则直接获取，接着再获取各类子表的数据，同时还需要serach同名的，可以外挂的字幕，具体可参考ret.SearchExternalSubtitles()，参考func 
    - 返回之后check version，Keyframes不合格则需要将各各子表的Keyframes置为空
    - extract不合格，启动后台进程解析
- media_info不存在解析数据
- check之前是否依旧有在解析sha值相同的操作

```go
func (s *Metadata) storeFreshMetadata(ctx context.Context, path string, sha string) (*MediaInfo, error) {
    // check之前是否依旧有在解析sha值相同的操作
	get_running, set := s.lock.Start(sha)
	if get_running != nil {
		return get_running()
	}


    // 不存在解析该sha值的操作，则开始尝试解析获取MediaInfo，返回值就是MediaInfo
	ret, err := s.retriveMediaInfo(ctx, path, sha)
	if err != nil {
		return set(nil, err)
	}

    //
}
```

# Metadata组件

```go
type Metadata struct {
	lock            RunLock[string, *MediaInfo] //    key为sha
	extractLock     RunLock[string, any]        //    key为sha
	keyframeLock    RunLock[KeyframeKey, *Keyframe]
	storage         storage.StorageBackend
}

type Keyframe struct {
	Keyframes []float64
	IsDone    bool
	info      *KeyframeInfo
}
type KeyframeInfo struct {
	ready     sync.WaitGroup
	mutex     sync.RWMutex
	listeners []func(keyframesLen int)
}

type KeyframeKey struct {
	Sha     string
	IsVideo bool
	Index   uint32
}
```
