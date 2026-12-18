package library

import (
	"context"
	"database/sql"
	"fmt"
	"strconv"
	"strings"
)

const (
	CoastSampleCount   = 360
	CoastFeaturedCount = len(coastFront)
)

var coastFront = [...]struct{ title, synopsis string }{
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

var coastPlaces = strings.Fields("白帆町 萤火岬 月见坂 小春岛 雾灯街 栖星湾 潮音巷 碧空站 灰鲸港 风铃台 雨织川 六月桥 玻璃山 星砂滩 鹿鸣丘 浅羽市 南风里 橘子海 枫叶浦 晨雾谷")
var coastStories = strings.Fields("晚班邮差 星期八 海边书店 夜航日记 第三封信 纸飞机 小小天文台 无声电台 风筝大会 第二场初雪 蓝色假期 气象社 灯影剧场 旧照相馆 最后一班巴士 夏末祭典 时间胶囊 雨伞失物招领处")

func CoastSampleBook(index int) WorkInput {
	state := [...]string{"playing", "playing", "completed", "on_hold", "completed", "unplayed", "unplayed", "completed"}
	work := WorkInput{Progress: state[index%len(state)], Favorite: index%7 == 1 || index == 3}
	if index < CoastFeaturedCount {
		work.Title, work.Synopsis = coastFront[index].title, coastFront[index].synopsis
		return work
	}
	n := index - CoastFeaturedCount
	work.Title = coastPlaces[n%len(coastPlaces)] + "的" + coastStories[n/len(coastPlaces)%len(coastStories)]
	if volume := n / (len(coastPlaces) * len(coastStories)); volume > 0 {
		work.Title += fmt.Sprintf(" · 第 %d 卷", volume+1)
	}
	return work
}

func (l *Library) CoastSamples(ctx context.Context) ([]string, error) {
	return coastSamples(ctx, l.db)
}

func coastSamples(ctx context.Context, db interface {
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
}) ([]string, error) {
	rows, err := db.QueryContext(ctx, `SELECT w.id, w.title, w.synopsis FROM works w
        WHERE (w.id BETWEEN 1 AND ? OR (
          w.id=361 AND w.title='夏空寄来的明信片' AND w.progress='playing'
          AND w.cover_ref IS NULL AND w.background_ref IS NULL AND w.personal_rating IS NULL
          AND w.historical_play_ms IS NULL AND w.favorite=0
          AND NOT EXISTS (SELECT 1 FROM play_sessions WHERE work_id=w.id)
          AND (SELECT count(*) FROM manual_play_records WHERE work_id=w.id)=1
          AND EXISTS (SELECT 1 FROM manual_play_records WHERE work_id=w.id
             AND played_date='2026-12-19' AND credited_ms=2220000)))
          AND w.vndb_id IS NULL
          AND NOT EXISTS (SELECT 1 FROM launch_configs c WHERE c.work_id=w.id)
        ORDER BY w.id`, CoastSampleCount)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	ids := make([]string, 0, CoastSampleCount)
	for rows.Next() {
		var id int
		var title, synopsis string
		if err := rows.Scan(&id, &title, &synopsis); err != nil {
			return nil, err
		}
		if id == 361 {
			if len(ids) >= CoastSampleCount/2 {
				ids = append(ids, strconv.Itoa(id))
			}
			continue
		}
		expected := CoastSampleBook(CoastSampleCount - id)
		if title == expected.Title && synopsis == expected.Synopsis {
			ids = append(ids, strconv.Itoa(id))
		}
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if len(ids) < CoastSampleCount/2 {
		return []string{}, nil
	}
	return ids, nil
}
