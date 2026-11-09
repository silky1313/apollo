主要看个重要接口的完整流程


# /:path/info
返回：src.MediaInfo
```go
type MediaInfo struct {
	// Auto-increment id used as foreign key for related tables.
	Id int32 `json:"id" db:"id"`
	// The sha1 of the video file.
	Sha string `json:"sha" db:"sha"`
	/// The internal path of the video file.
	Path string `json:"path" db:"path"`
	/// The extension currently used to store this video file
    // 文件拓展名称 mkv，mp4
	Extension string `json:"extension" db:"extension"`
	/// The whole mimetype (defined as the RFC 6381). ex: `video/mp4; codecs=\"avc1.640028, mp4a.40.2\"`
    // 拼法是：用文件后缀查出容器类型，再接上第一条视频轨和第一条音轨的编码名。例如 a.mp4 里是 H.264 加 AAC，结果类似：
    // video/mp4; codecs="avc1.640028, mp4a.40.2"
	MimeCodec *string `json:"mimeCodec" db:"mime_codec"`
	/// The file size of the video file.
	Size int64 `json:"size" db:"size"`
	/// The length of the media in seconds.
	Duration float64 `json:"duration" db:"duration"`
	/// The container of the video file of this episode.
    //// 具体也不知道干啥的
	Container *string `json:"container" db:"container"`
	/// Version of the metadata. This can be used to invalidate older metadata from db if the extraction code has changed.
	Versions Versions `json:"versions" db:"versions"`

	/// The list of videos if there are multiples.
	Videos []Video `json:"videos" db:"-"`
	/// The list of audio tracks.
	Audios []Audio `json:"audios" db:"-"`
	/// The list of subtitles tracks.
	Subtitles []Subtitle `json:"subtitles" db:"-"`
	/// The list of fonts that can be used to display subtitles.
	Fonts []string `json:"fonts" db:"fonts"`
	/// The list of chapters. See Chapter for more information.
	Chapters []Chapter `json:"chapters" db:"-"`

	/// lock used to read/set keyframes of video/audio
	lock sync.Mutex `json:"-" db:"-"`
}
```

- ffprobe 产生 ProbeData, 作为数据来源
- 接着会转存到gocoder.info，gocoder.videos，gocoder.audios，gocoder.subtitles，gocoder.chapters四张表中
- 同时会有与视频同级别的外挂字幕被加入最终结果，不过外挂字幕是不存入db的，db只寸ffprobe解析出来的字幕
- 因为项目好像还维护了挺久，所以会有一些多版本文件，MediaInfo会有一个版本字段
```
Versions Versions `json:"versions" db:"versions"`
type Versions struct {
	Info        int32 `json:"info" db:"ver_info"`
	Extract     int32 `json:"extract" db:"ver_extract"`
	Thumbs      int32 `json:"thumbs" db:"ver_thumbs"`
	Keyframes   int32 `json:"keyframes" db:"ver_keyframes"`
	Fingerprint int32 `json:"fingerprint" db:"ver_fingerprint"`
	/// List of sha this was fingerprinted with
	FpWith []string `json:"fpWith" db:"ver_fp_with"`
}
一些版本落后的数据需要清空
```

# master.m3u8
本质数据以来于/:path/info接口差不多，主要是metadata service GetMetadata方法
只是最后的返回形式不太一样
这里我们就看看最终的返回格式，函数也只是拼出最终的返回格式


```
#EXTM3U
#EXT-X-VERSION:7
#EXT-X-MEDIA:TYPE=AUDIO,GROUP-ID="a-original",LANGUAGE="eng",NAME="English",DEFAULT=YES,CHANNELS="6",URI="audio/0/original/index.m3u8?clientId=abc"
#EXT-X-MEDIA:TYPE=AUDIO,GROUP-ID="a-192k",LANGUAGE="eng",NAME="English",DEFAULT=YES,CHANNELS="2",URI="audio/0/192k/index.m3u8?clientId=abc"
#EXT-X-MEDIA:TYPE=AUDIO,GROUP-ID="a-128k",LANGUAGE="eng",NAME="English",DEFAULT=YES,CHANNELS="2",URI="audio/0/128k/index.m3u8?clientId=abc"

#EXT-X-MEDIA:TYPE=AUDIO,GROUP-ID="a-original",LANGUAGE="jpn",NAME="Japanese",CHANNELS="2",URI="audio/1/original/index.m3u8?clientId=abc"
#EXT-X-MEDIA:TYPE=AUDIO,GROUP-ID="a-192k",LANGUAGE="jpn",NAME="Japanese",CHANNELS="2",URI="audio/1/192k/index.m3u8?clientId=abc"
#EXT-X-MEDIA:TYPE=AUDIO,GROUP-ID="a-128k",LANGUAGE="jpn",NAME="Japanese",CHANNELS="2",URI="audio/1/128k/index.m3u8?clientId=abc"


#EXT-X-MEDIA:TYPE=VIDEO,GROUP-ID="original",LANGUAGE="eng",NAME="English",DEFAULT=YES
#EXT-X-MEDIA:TYPE=VIDEO,GROUP-ID="transcode",LANGUAGE="eng",NAME="English",DEFAULT=YES
#EXT-X-MEDIA:TYPE=VIDEO,GROUP-ID="720p",LANGUAGE="eng",NAME="English",DEFAULT=YES
#EXT-X-MEDIA:TYPE=VIDEO,GROUP-ID="480p",LANGUAGE="eng",NAME="English",DEFAULT=YES
#EXT-X-MEDIA:TYPE=VIDEO,GROUP-ID="360p",LANGUAGE="eng",NAME="English",DEFAULT=YES
#EXT-X-MEDIA:TYPE=VIDEO,GROUP-ID="240p",LANGUAGE="eng",NAME="English",DEFAULT=YES

#EXT-X-MEDIA:TYPE=VIDEO,GROUP-ID="original",LANGUAGE="jpn",NAME="Japanese",URI="1/original/index.m3u8?clientId=abc"
#EXT-X-MEDIA:TYPE=VIDEO,GROUP-ID="transcode",LANGUAGE="jpn",NAME="Japanese",URI="1/transcode/index.m3u8?clientId=abc"
#EXT-X-MEDIA:TYPE=VIDEO,GROUP-ID="720p",LANGUAGE="jpn",NAME="Japanese",URI="1/720p/index.m3u8?clientId=abc"
#EXT-X-MEDIA:TYPE=VIDEO,GROUP-ID="480p",LANGUAGE="jpn",NAME="Japanese",URI="1/480p/index.m3u8?clientId=abc"
#EXT-X-MEDIA:TYPE=VIDEO,GROUP-ID="360p",LANGUAGE="jpn",NAME="Japanese",URI="1/360p/index.m3u8?clientId=abc"
#EXT-X-MEDIA:TYPE=VIDEO,GROUP-ID="240p",LANGUAGE="jpn",NAME="Japanese",URI="1/240p/index.m3u8?clientId=abc"


#EXT-X-STREAM-INF:AVERAGE-BANDWIDTH=4000000,BANDWIDTH=5000000,RESOLUTION=1920x1080,CODECS="hvc1.1.6.L120.90,ac-3",AUDIO="a-original",CLOSED-CAPTIONS=NONE
0/original/index.m3u8?clientId=abc
#EXT-X-STREAM-INF:AVERAGE-BANDWIDTH=4000000,BANDWIDTH=5000000,RESOLUTION=1920x1080,CODECS="hvc1.1.6.L120.90,mp4a.40.2",AUDIO="a-192k",CLOSED-CAPTIONS=NONE
0/original/index.m3u8?clientId=abc
#EXT-X-STREAM-INF:AVERAGE-BANDWIDTH=4000000,BANDWIDTH=5000000,RESOLUTION=1920x1080,CODECS="avc1.640028,ac-3",AUDIO="a-original",CLOSED-CAPTIONS=NONE
0/transcode/index.m3u8?clientId=abc
#EXT-X-STREAM-INF:AVERAGE-BANDWIDTH=4000000,BANDWIDTH=5000000,RESOLUTION=1920x1080,CODECS="avc1.640028,mp4a.40.2",AUDIO="a-192k",CLOSED-CAPTIONS=NONE
0/transcode/index.m3u8?clientId=abc
#EXT-X-STREAM-INF:AVERAGE-BANDWIDTH=2400000,BANDWIDTH=4000000,RESOLUTION=1280x720,CODECS="avc1.640028,mp4a.40.2",AUDIO="a-192k",CLOSED-CAPTIONS=NONE
0/720p/index.m3u8?clientId=abc
#EXT-X-STREAM-INF:AVERAGE-BANDWIDTH=1200000,BANDWIDTH=2100000,RESOLUTION=853x480,CODECS="avc1.640028,mp4a.40.2",AUDIO="a-128k",CLOSED-CAPTIONS=NONE
0/480p/index.m3u8?clientId=abc
#EXT-X-STREAM-INF:AVERAGE-BANDWIDTH=800000,BANDWIDTH=1400000,RESOLUTION=640x360,CODECS="avc1.640028,mp4a.40.2",AUDIO="a-128k",CLOSED-CAPTIONS=NONE
0/360p/index.m3u8?clientId=abc
#EXT-X-STREAM-INF:AVERAGE-BANDWIDTH=400000,BANDWIDTH=700000,RESOLUTION=427x240,CODECS="avc1.640028,mp4a.40.2",AUDIO="a-128k",CLOSED-CAPTIONS=NONE
0/240p/index.m3u8?clientId=abc
```

# index.m3u8
这个是获取分片数据的请求路径的
FileStream -> 获取index的VideoStream -> videoStream存储Keyframes ->  最后读取Keyframes 返回即可

# :chunk
GetVideoSegment 和 GetVideoInit函数本质相同
