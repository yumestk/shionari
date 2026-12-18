package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/yumestk/shionari/internal/library"
	"github.com/yumestk/shionari/internal/storage"
)

var front = []struct{ title, synopsis string }{
	{"海风投递所", "离岛前的最后一周，我在停业多年的邮局里找到一叠信。收信人都是我，邮戳却来自明年夏天。"},
	{"月曜日の灯台守", "岛上的灯塔每逢周一就会熄灭。只有坐在末班渡轮上，才能看见有人在塔顶打出旗语。"},
	{"晴天借阅证", "图书馆的窗边多了一排空书架。管理员说，小时候借走的那个晴天，该还了。"},
	{"彼岸の時刻表", "一年只有一天，站台背面的时刻表会重新亮起。"},
	{"波打ち際のピアノ", "退潮后露出的琴键，弹得出她在毕业典礼上没能唱完的那一段。"},
	{"黄昏慢车", "列车经过隧道时，我和邻座交换了一张过期车票。"},
	{"雨粒と青い切符", "入梅那天，车站的售票机吐出了一张手绘的地图。"},
	{"第七盏渔火", "爷爷的航海日志上，每一页都画着七点微光。"},
	{"砂時計の港", "码头上的沙漏每翻转一次，海边的街道就会多出一户人家。"},
	{"北纬三十五度的雪", "暑假结束前，商店街下了一场只停留在屋檐上的雪。"},
	{"空色の伝言板", "旧校舍的留言板总比天气预报早一天知道明天的风向。"},
	{"弦月修理铺", "巷口新开的小店只修两样东西，八音盒，还有失约的夜晚。"},
	{"听说每到八月的最后一场阵雨，通往旧港的末班电车就会在海面上多停一站", ""},
}

var places = strings.Fields("白帆町 萤火岬 月见坂 小春岛 雾灯街 栖星湾 潮音巷 碧空站 灰鲸港 风铃台 雨织川 六月桥 玻璃山 星砂滩 鹿鸣丘 浅羽市 南风里 橘子海 枫叶浦 晨雾谷")
var stories = strings.Fields("晚班邮差 星期八 海边书店 夜航日记 第三封信 纸飞机 小小天文台 无声电台 风筝大会 第二场初雪 蓝色假期 气象社 灯影剧场 旧照相馆 最后一班巴士 夏末祭典 时间胶囊 雨伞失物招领处")

func book(index int) library.WorkInput {
	state := [...]string{"playing", "playing", "completed", "on_hold", "completed", "unplayed", "unplayed", "completed"}
	work := library.WorkInput{Progress: state[index%len(state)], Favorite: index%7 == 1 || index == 3}
	if index < len(front) {
		work.Title, work.Synopsis = front[index].title, front[index].synopsis
		return work
	}
	n := index - len(front)
	work.Title = places[n%len(places)] + "的" + stories[n/len(places)%len(stories)]
	if volume := n / (len(places) * len(stories)); volume > 0 {
		work.Title += fmt.Sprintf(" · 第 %d 卷", volume+1)
	}
	return work
}

func record(ctx context.Context, lib *library.Library, index int, now time.Time) error {
	work, err := lib.Create(ctx, book(index))
	if err != nil || work.Progress == "unplayed" {
		return err
	}

	daysAgo := 21 + index*5%3650
	sessions := 3 + index%6
	if index < len(front) {
		daysAgo = max(0, index-1)
		sessions = 10 + index%4
	}
	for visit := range sessions {
		input := library.ManualPlayInput{
			Date:    now.AddDate(0, 0, -daysAgo-visit*(2+index%5)).Format(time.DateOnly),
			Minutes: int64(18 + (63+index*89+visit*29)%117),
		}
		if err := lib.SaveManualPlay(ctx, work.ID, "", input, now); err != nil {
			return err
		}
	}

	var archive library.PersonalInput
	if work.Progress == "completed" {
		rating := 66 + index*13%35
		finished := now.AddDate(0, 0, -daysAgo).Format(time.DateOnly)
		archive.Rating, archive.CompletedDate = &rating, &finished
	}
	if index%4 == 0 {
		minutes := int64(335 + index%19*47)
		archive.HistoricalMinutes = &minutes
	}
	if archive.Rating != nil || archive.HistoricalMinutes != nil {
		_, err = lib.SavePersonal(ctx, work.ID, archive)
	}
	return err
}

func create(path, art string, count int) error {
	if storage.SchemaVersion() != 8 {
		return errors.New("此样本仅支持 v8 数据库")
	}
	root, err := filepath.Abs(path)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(root), 0700); err != nil {
		return err
	}
	if err := os.Mkdir(root, 0700); err != nil {
		return fmt.Errorf("必须指定全新的目录：%w", err)
	}
	ctx := context.Background()
	db, err := storage.Open(ctx, filepath.Join(root, "shionari.sqlite"))
	if err != nil {
		return err
	}
	lib := library.New(db, root)
	now := time.Now()
	for index := count - 1; index >= 0; index-- {
		if err := record(ctx, lib, index, now); err != nil {
			return errors.Join(fmt.Errorf("第 %d 部：%w", index+1, err), db.Close())
		}
	}
	if art != "" {
		works, err := lib.List(ctx)
		if err != nil {
			return errors.Join(err, db.Close())
		}
		for i, w := range works {
			for _, kind := range []string{"cover", "background"} {
				path := filepath.Join(art, fmt.Sprintf("%d-%s.png", i+1, kind))
				if _, err := os.Stat(path); errors.Is(err, os.ErrNotExist) {
					continue
				}
				if kind == "cover" {
					_, err = lib.SetCover(ctx, w.ID, path)
				} else {
					_, err = lib.SetBackground(ctx, w.ID, path)
				}
				if err != nil {
					return errors.Join(err, db.Close())
				}
			}
		}
	}
	return db.Close()
}

func main() {
	count := flag.Int("count", 360, "合成作品数量")
	art := flag.String("art", "", "可选插画目录，按 1-cover.png 和 1-background.png 命名")
	flag.Parse()
	if flag.NArg() != 1 || strings.TrimSpace(flag.Arg(0)) == "" || *count < 0 {
		log.Fatal("用法：go run ./scripts/coast-fixture [-count 360] <全新目录>")
	}
	if err := create(flag.Arg(0), *art, *count); err != nil {
		log.Fatal(err)
	}
	fmt.Printf("v8 · %d 部作品 · %s\n", *count, flag.Arg(0))
}
