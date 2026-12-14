package netease

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"reflect"
	"strings"
	"testing"
	"time"
)

// The mutual-follows request reads numeric and string IDs and prefers the listener's remark.
func TestTogetherMutualFollows(t *testing.T) {
	old := http.DefaultTransport
	defer func() { http.DefaultTransport = old }()
	for _, tc := range []struct {
		name, body string
		want       []TogetherFriend
	}{
		{"friends", `{"code":200,"data":{"mutualFollowLists":[
			{"userInfo":{"userId":12001,"nickname":"昵称","avatarUrl":"https://example.test/1"},
			 "customNickname":"备注","online":true,"lastListen":true,"lastTime":1794801600000,"inRoom":true},
			{"userInfo":{"userId":"12002","nickname":"原昵称","avatarUrl":"https://example.test/2"},
			 "customNickname":"","online":false,"lastListen":false,"lastTime":0},
			{"userInfo":{"userId":"bad"}}
		]}}`, []TogetherFriend{
			{UserID: 12001, Nickname: "备注", AvatarURL: "https://example.test/1", Online: true, LastListen: true, LastTime: 1794801600000},
			{UserID: 12002, Nickname: "原昵称", AvatarURL: "https://example.test/2"},
		}},
		{"empty", `{"code":200,"data":{"mutualFollowLists":[]}}`, []TogetherFriend{}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			http.DefaultTransport = songContextTransport(func(r *http.Request) (*http.Response, error) {
				if r.Method != http.MethodPost || r.URL.Path != "/eapi/listen/together/mutual/follows/get/v2" {
					t.Errorf("request = %s %s", r.Method, r.URL.Path)
				}
				return &http.Response{StatusCode: 200, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(tc.body)), Request: r}, nil
			})
			got, err := TogetherMutualFollows()
			if err != nil || !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("got %+v, %v, want %+v", got, err, tc.want)
			}
		})
	}
}

func TestParseTogetherLink(t *testing.T) {
	room, inviter, err := ParseTogetherLink("快来和我一起听 https://st.music.163.com/listen-together/share/?songId=5&roomId=ab-12&inviterId=42 （来自网易云音乐）")
	if err != nil || room != "ab-12" || inviter != 42 {
		t.Fatalf("got %q %d %v", room, inviter, err)
	}
	if _, _, err := ParseTogetherLink("https://st.music.163.com/listen-together/multishare/?roomId=1&inviterId=2"); !errors.Is(err, ErrTogetherMulti) {
		t.Fatalf("multishare: %v", err)
	}
	for _, bad := range []string{"", "https://music.163.com/?roomId=1&inviterId=2",
		"https://st.music.163.com/listen-together/share/?roomId=1", "https://st.music.163.com/listen-together/share/?roomId=a%20b&inviterId=2"} {
		if _, _, err := ParseTogetherLink(bad); err == nil {
			t.Errorf("%q parsed", bad)
		}
	}
	link := TogetherLink("ab-12", 42, 5)
	if room, inviter, err := ParseTogetherLink(link); err != nil || room != "ab-12" || inviter != 42 {
		t.Fatalf("own link %s: %q %d %v", link, room, inviter, err)
	}
}

func TestTogetherSnapshotDecodes(t *testing.T) {
	body := `{"playCommand":{"userId":"7","commandType":"GOTO","progress":1500,"playStatus":"PLAY",
		"formerSongId":"-1","targetSongId":"33","clientSeq":3,"serverSeq":1700000000000},
		"playlist":{"displayList":{"result":["33",44,{"songId":55}],"changed":true},
		"randomList":{"result":[44,"33"]},"playMode":"RANDOM","version":[{"userId":7,"version":2}]}}`
	var snap TogetherSnapshot
	if err := json.Unmarshal([]byte(body), &snap); err != nil {
		t.Fatal(err)
	}
	c := snap.Command
	if c == nil || c.UserID != 7 || c.TargetSongID != 33 || c.FormerSongID != 0 || c.ServerSeq != 1700000000000 {
		t.Fatalf("command %+v", c)
	}
	l := snap.List
	if l == nil || !reflect.DeepEqual(l.Display, []TogetherID{33, 44, 55}) || !reflect.DeepEqual(l.Random, []TogetherID{44, 33}) ||
		l.Mode != TogetherRandom || len(l.Versions) != 1 || l.Versions[0].Version != 2 {
		t.Fatalf("list %+v", l)
	}
	var empty TogetherSnapshot
	if err := json.Unmarshal([]byte(`{}`), &empty); err != nil || empty.Command != nil || empty.List != nil {
		t.Fatalf("empty %+v %v", empty, err)
	}
}

// A playing command's position runs on from when NetEase took it; a
// paused one stays where it was.
func TestTogetherCommandPosition(t *testing.T) {
	at := time.UnixMilli(1700000000000)
	c := TogetherCommand{Progress: 1500, PlayStatus: TogetherPlay, ServerSeq: at.UnixMilli()}
	if got := c.Position(at.Add(2 * time.Second)); got != 3500*time.Millisecond {
		t.Fatalf("playing: %s", got)
	}
	c.PlayStatus = TogetherPause
	if got := c.Position(at.Add(2 * time.Second)); got != 1500*time.Millisecond {
		t.Fatalf("paused: %s", got)
	}
}
