package playback

import (
	"strings"
	"testing"

	"github.com/silky1313/apollo/video-server/internal/dto"
)

func TestFileStreamGetMasterH264HighIncludesTranscode(t *testing.T) {
	language := "en"
	videoCodec := "avc1.640028"
	audioCodec := "mp4a.40.2"
	query := "clientId=abc&collection=movies&path=demo%2Fa.mkv"
	stream := &FileStream{
		Info: &dto.MediaInfoResult{
			Videos: []dto.MediaVideoResult{{
				Index: 0, Language: &language, MIMECodec: &videoCodec,
				Width: 1920, Height: 1080, Bitrate: 5_000_000, IsDefault: true,
			}},
			Audios: []dto.MediaAudioResult{{
				Index: 0, Language: &language, MIMECodec: &audioCodec,
				Channels: 2, Bitrate: 160_000, IsDefault: true,
			}},
		},
	}

	got := stream.GetMaster(query)
	want := `#EXTM3U
#EXT-X-VERSION:7
#EXT-X-MEDIA:TYPE=AUDIO,GROUP-ID="a-original",LANGUAGE="en",NAME="en",DEFAULT=YES,CHANNELS="2",URI="audio/0/original/index.m3u8?clientId=abc&collection=movies&path=demo%2Fa.mkv"
#EXT-X-MEDIA:TYPE=AUDIO,GROUP-ID="a-192k",LANGUAGE="en",NAME="en",DEFAULT=YES,CHANNELS="2",URI="audio/0/192k/index.m3u8?clientId=abc&collection=movies&path=demo%2Fa.mkv"
#EXT-X-MEDIA:TYPE=AUDIO,GROUP-ID="a-128k",LANGUAGE="en",NAME="en",DEFAULT=YES,CHANNELS="2",URI="audio/0/128k/index.m3u8?clientId=abc&collection=movies&path=demo%2Fa.mkv"


#EXT-X-STREAM-INF:AVERAGE-BANDWIDTH=4000000,BANDWIDTH=5000000,RESOLUTION=1920x1080,CODECS="avc1.640028,mp4a.40.2",AUDIO="a-original",CLOSED-CAPTIONS=NONE
0/original/index.m3u8?clientId=abc&collection=movies&path=demo%2Fa.mkv
#EXT-X-STREAM-INF:AVERAGE-BANDWIDTH=4000000,BANDWIDTH=5000000,RESOLUTION=1920x1080,CODECS="avc1.640028,mp4a.40.2",AUDIO="a-original",CLOSED-CAPTIONS=NONE
0/transcode/index.m3u8?clientId=abc&collection=movies&path=demo%2Fa.mkv
#EXT-X-STREAM-INF:AVERAGE-BANDWIDTH=2400000,BANDWIDTH=4000000,RESOLUTION=1280x720,CODECS="avc1.640028,mp4a.40.2",AUDIO="a-192k",CLOSED-CAPTIONS=NONE
0/720p/index.m3u8?clientId=abc&collection=movies&path=demo%2Fa.mkv
#EXT-X-STREAM-INF:AVERAGE-BANDWIDTH=1200000,BANDWIDTH=2100000,RESOLUTION=853x480,CODECS="avc1.640028,mp4a.40.2",AUDIO="a-128k",CLOSED-CAPTIONS=NONE
0/480p/index.m3u8?clientId=abc&collection=movies&path=demo%2Fa.mkv
#EXT-X-STREAM-INF:AVERAGE-BANDWIDTH=800000,BANDWIDTH=1400000,RESOLUTION=640x360,CODECS="avc1.640028,mp4a.40.2",AUDIO="a-128k",CLOSED-CAPTIONS=NONE
0/360p/index.m3u8?clientId=abc&collection=movies&path=demo%2Fa.mkv
#EXT-X-STREAM-INF:AVERAGE-BANDWIDTH=400000,BANDWIDTH=700000,RESOLUTION=427x240,CODECS="avc1.640028,mp4a.40.2",AUDIO="a-128k",CLOSED-CAPTIONS=NONE
0/240p/index.m3u8?clientId=abc&collection=movies&path=demo%2Fa.mkv
`
	if got != want {
		t.Fatalf("master =\n%s\nwant =\n%s", got, want)
	}
}

func TestFileStreamGetMasterPCMOmitsOriginalAudio(t *testing.T) {
	language := "en"
	videoCodec := "avc1.640028"
	query := "q"
	stream := &FileStream{
		Info: &dto.MediaInfoResult{
			Videos: []dto.MediaVideoResult{{
				Index: 0, Language: &language, MIMECodec: &videoCodec,
				Width: 1920, Height: 1080, Bitrate: 5_000_000, IsDefault: true,
			}},
			Audios: []dto.MediaAudioResult{{
				Index: 0, Language: &language,
				Channels: 2, Bitrate: 1_536_000, IsDefault: true,
			}},
		},
	}

	got := stream.GetMaster(query)
	want := `#EXTM3U
#EXT-X-VERSION:7
#EXT-X-MEDIA:TYPE=AUDIO,GROUP-ID="a-192k",LANGUAGE="en",NAME="en",DEFAULT=YES,CHANNELS="2",URI="audio/0/192k/index.m3u8?q"
#EXT-X-MEDIA:TYPE=AUDIO,GROUP-ID="a-128k",LANGUAGE="en",NAME="en",DEFAULT=YES,CHANNELS="2",URI="audio/0/128k/index.m3u8?q"


#EXT-X-STREAM-INF:AVERAGE-BANDWIDTH=4000000,BANDWIDTH=5000000,RESOLUTION=1920x1080,CODECS="avc1.640028,mp4a.40.2",AUDIO="a-192k",CLOSED-CAPTIONS=NONE
0/original/index.m3u8?q
#EXT-X-STREAM-INF:AVERAGE-BANDWIDTH=4000000,BANDWIDTH=5000000,RESOLUTION=1920x1080,CODECS="avc1.640028,mp4a.40.2",AUDIO="a-192k",CLOSED-CAPTIONS=NONE
0/transcode/index.m3u8?q
#EXT-X-STREAM-INF:AVERAGE-BANDWIDTH=2400000,BANDWIDTH=4000000,RESOLUTION=1280x720,CODECS="avc1.640028,mp4a.40.2",AUDIO="a-192k",CLOSED-CAPTIONS=NONE
0/720p/index.m3u8?q
#EXT-X-STREAM-INF:AVERAGE-BANDWIDTH=1200000,BANDWIDTH=2100000,RESOLUTION=853x480,CODECS="avc1.640028,mp4a.40.2",AUDIO="a-128k",CLOSED-CAPTIONS=NONE
0/480p/index.m3u8?q
#EXT-X-STREAM-INF:AVERAGE-BANDWIDTH=800000,BANDWIDTH=1400000,RESOLUTION=640x360,CODECS="avc1.640028,mp4a.40.2",AUDIO="a-128k",CLOSED-CAPTIONS=NONE
0/360p/index.m3u8?q
#EXT-X-STREAM-INF:AVERAGE-BANDWIDTH=400000,BANDWIDTH=700000,RESOLUTION=427x240,CODECS="avc1.640028,mp4a.40.2",AUDIO="a-128k",CLOSED-CAPTIONS=NONE
0/240p/index.m3u8?q
`
	if got != want {
		t.Fatalf("master =\n%s\nwant =\n%s", got, want)
	}
	if strings.Contains(got, "a-original") {
		t.Fatal("pcm source advertised an original audio rendition")
	}
}

func TestFileStreamGetMasterHEVCIncludesTranscode(t *testing.T) {
	language := "ja"
	title := "Commentary"
	videoCodec := "hvc1.1.4.L120.B0"
	audioCodec := "ec-3"
	query := "q"
	stream := &FileStream{
		Info: &dto.MediaInfoResult{
			Videos: []dto.MediaVideoResult{{
				Index: 0, MIMECodec: &videoCodec,
				Width: 1280, Height: 720, Bitrate: 3_000_000, IsDefault: true,
			}},
			Audios: []dto.MediaAudioResult{{
				Index: 0, Title: &title, Language: &language, MIMECodec: &audioCodec,
				Channels: 6, Bitrate: 640_000, IsDefault: true,
			}},
		},
	}

	got := stream.GetMaster(query)
	want := `#EXTM3U
#EXT-X-VERSION:7
#EXT-X-MEDIA:TYPE=AUDIO,GROUP-ID="a-original",LANGUAGE="ja",NAME="Commentary",DEFAULT=YES,CHANNELS="6",URI="audio/0/original/index.m3u8?q"
#EXT-X-MEDIA:TYPE=AUDIO,GROUP-ID="a-192k",LANGUAGE="ja",NAME="Commentary",DEFAULT=YES,CHANNELS="2",URI="audio/0/192k/index.m3u8?q"
#EXT-X-MEDIA:TYPE=AUDIO,GROUP-ID="a-128k",LANGUAGE="ja",NAME="Commentary",DEFAULT=YES,CHANNELS="2",URI="audio/0/128k/index.m3u8?q"


#EXT-X-STREAM-INF:AVERAGE-BANDWIDTH=2400000,BANDWIDTH=3000000,RESOLUTION=1280x720,CODECS="hvc1.1.4.L120.B0,ec-3",AUDIO="a-original",CLOSED-CAPTIONS=NONE
0/original/index.m3u8?q
#EXT-X-STREAM-INF:AVERAGE-BANDWIDTH=2400000,BANDWIDTH=3000000,RESOLUTION=1280x720,CODECS="hvc1.1.4.L120.B0,mp4a.40.2",AUDIO="a-192k",CLOSED-CAPTIONS=NONE
0/original/index.m3u8?q
#EXT-X-STREAM-INF:AVERAGE-BANDWIDTH=2400000,BANDWIDTH=3000000,RESOLUTION=1280x720,CODECS="avc1.640028,ec-3",AUDIO="a-original",CLOSED-CAPTIONS=NONE
0/transcode/index.m3u8?q
#EXT-X-STREAM-INF:AVERAGE-BANDWIDTH=2400000,BANDWIDTH=3000000,RESOLUTION=1280x720,CODECS="avc1.640028,mp4a.40.2",AUDIO="a-192k",CLOSED-CAPTIONS=NONE
0/transcode/index.m3u8?q
#EXT-X-STREAM-INF:AVERAGE-BANDWIDTH=1200000,BANDWIDTH=2100000,RESOLUTION=853x480,CODECS="avc1.640028,mp4a.40.2",AUDIO="a-128k",CLOSED-CAPTIONS=NONE
0/480p/index.m3u8?q
#EXT-X-STREAM-INF:AVERAGE-BANDWIDTH=800000,BANDWIDTH=1400000,RESOLUTION=640x360,CODECS="avc1.640028,mp4a.40.2",AUDIO="a-128k",CLOSED-CAPTIONS=NONE
0/360p/index.m3u8?q
#EXT-X-STREAM-INF:AVERAGE-BANDWIDTH=400000,BANDWIDTH=700000,RESOLUTION=427x240,CODECS="avc1.640028,mp4a.40.2",AUDIO="a-128k",CLOSED-CAPTIONS=NONE
0/240p/index.m3u8?q
`
	if got != want {
		t.Fatalf("master =\n%s\nwant =\n%s", got, want)
	}
}

func TestFileStreamGetMasterMultipleVideos(t *testing.T) {
	en := "en"
	ja := "ja"
	title := "Commentary"
	videoCodec := "avc1.640028"
	audioCodec := "mp4a.40.2"
	query := "q"
	stream := &FileStream{
		Info: &dto.MediaInfoResult{
			Videos: []dto.MediaVideoResult{
				{
					Index: 0, Language: &en, MIMECodec: &videoCodec,
					Width: 1280, Height: 200, Bitrate: 100_000, IsDefault: true,
				},
				{
					Index: 1, Title: &title, Language: &ja, MIMECodec: &videoCodec,
					Width: 1280, Height: 200, Bitrate: 100_000,
				},
			},
			Audios: []dto.MediaAudioResult{{
				Index: 0, MIMECodec: &audioCodec, Channels: 2, Bitrate: 128_000, IsDefault: true,
			}},
		},
	}

	got := stream.GetMaster(query)
	want := `#EXTM3U
#EXT-X-VERSION:7
#EXT-X-MEDIA:TYPE=AUDIO,GROUP-ID="a-original",NAME="Audio 0",DEFAULT=YES,CHANNELS="2",URI="audio/0/original/index.m3u8?q"
#EXT-X-MEDIA:TYPE=AUDIO,GROUP-ID="a-128k",NAME="Audio 0",DEFAULT=YES,CHANNELS="2",URI="audio/0/128k/index.m3u8?q"


#EXT-X-MEDIA:TYPE=VIDEO,GROUP-ID="original",LANGUAGE="en",NAME="en",DEFAULT=YES
#EXT-X-MEDIA:TYPE=VIDEO,GROUP-ID="transcode",LANGUAGE="en",NAME="en",DEFAULT=YES

#EXT-X-MEDIA:TYPE=VIDEO,GROUP-ID="original",LANGUAGE="ja",NAME="Commentary",URI="1/original/index.m3u8?q"
#EXT-X-MEDIA:TYPE=VIDEO,GROUP-ID="transcode",LANGUAGE="ja",NAME="Commentary",URI="1/transcode/index.m3u8?q"


#EXT-X-STREAM-INF:AVERAGE-BANDWIDTH=80000,BANDWIDTH=100000,RESOLUTION=1280x200,CODECS="avc1.640028,mp4a.40.2",AUDIO="a-original",CLOSED-CAPTIONS=NONE
0/original/index.m3u8?q
#EXT-X-STREAM-INF:AVERAGE-BANDWIDTH=80000,BANDWIDTH=100000,RESOLUTION=1280x200,CODECS="avc1.640028,mp4a.40.2",AUDIO="a-original",CLOSED-CAPTIONS=NONE
0/transcode/index.m3u8?q
`
	if got != want {
		t.Fatalf("master =\n%s\nwant =\n%s", got, want)
	}
}

func TestFileStreamGetMasterAudioOnlyUsesFirstTrackWhenNoneDefault(t *testing.T) {
	ja := "ja"
	audioCodec := "mp4a.40.2"
	stream := &FileStream{
		Info: &dto.MediaInfoResult{
			Audios: []dto.MediaAudioResult{
				{Index: 0, MIMECodec: &audioCodec, Channels: 6, Bitrate: 96_000},
				{Index: 1, Language: &ja, MIMECodec: &audioCodec, Channels: 2, Bitrate: 96_000, IsDefault: true},
			},
		},
	}

	got := stream.GetMaster("q")
	want := `#EXTM3U
#EXT-X-VERSION:7
#EXT-X-MEDIA:TYPE=AUDIO,GROUP-ID="a-original",NAME="Audio 0",CHANNELS="6",URI="audio/0/original/index.m3u8?q"
#EXT-X-MEDIA:TYPE=AUDIO,GROUP-ID="a-128k",NAME="Audio 0",CHANNELS="2",URI="audio/0/128k/index.m3u8?q"

#EXT-X-MEDIA:TYPE=AUDIO,GROUP-ID="a-original",LANGUAGE="ja",NAME="ja",DEFAULT=YES,CHANNELS="2",URI="audio/1/original/index.m3u8?q"
#EXT-X-MEDIA:TYPE=AUDIO,GROUP-ID="a-128k",LANGUAGE="ja",NAME="ja",DEFAULT=YES,CHANNELS="2",URI="audio/1/128k/index.m3u8?q"


`
	if got != want {
		t.Fatalf("master =\n%s\nwant =\n%s", got, want)
	}
	if strings.Contains(got, "#EXT-X-STREAM-INF") {
		t.Fatal("audio-only master included a video variant")
	}
}

func TestValidPlaybackQuality(t *testing.T) {
	if !ValidVideoQuality("original") || !ValidVideoQuality("transcode") || !ValidVideoQuality("1080p") || ValidVideoQuality("nope") {
		t.Fatal("video quality validation drifted")
	}
	if !ValidAudioQuality("original") || !ValidAudioQuality("128k") || ValidAudioQuality("1080p") {
		t.Fatal("audio quality validation drifted")
	}
}

func TestPlaybackStreamQuery(t *testing.T) {
	got := playbackStreamQuery(dto.GetPlaybackBaseParams{
		VideoCollection: "电影",
		Path:            "demo/a.mkv",
		ClientID:        "550e8400-e29b-41d4-a716-446655440000",
	})
	want := "clientId=550e8400-e29b-41d4-a716-446655440000&collection=%E7%94%B5%E5%BD%B1&path=demo%2Fa.mkv"
	if got != want {
		t.Fatalf("query = %s", got)
	}
}
