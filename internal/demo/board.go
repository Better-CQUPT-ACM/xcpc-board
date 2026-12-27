package demo

import (
	"fmt"
	"math/rand/v2"
	"strings"
	"time"

	"xcpc-board/internal/model"
)

func Generate(start, now time.Time, mode string) *model.Board {
	b := &model.Board{
		ID: mode + "-2026", Title: "2026 年大学生程序设计竞赛（新生赛）",
		Start: start.Unix(), End: start.Add(5 * time.Hour).Unix(), Freeze: start.Add(4 * time.Hour).Unix(),
		Unlocked: !now.Before(start.Add(5*time.Hour + 5*time.Minute)),
	}
	// Each column has a different difficulty and typical time to first solve (minutes).
	tasks := []struct {
		strength, earliest int
	}{
		{0, 225}, {1, 196}, {87, 5},
		{48, 24}, {2, 182}, {0, 238},
		{76, 8}, {38, 35}, {8, 110},
		{27, 28}, {5, 148}, {7, 96},
		{14, 66},
	}
	for i := range tasks {
		b.Problems = append(b.Problems, model.Problem{Label: string(rune('A' + i))})
	}
	names := strings.Fields(`
        林一帆 陈思远 李知夏 周明轩 顾清和 赵宇航 孙若宁 张子涵
        徐嘉禾 王俊杰 贺雨桐 梁亦辰 刘浩然 江晚晴 许星河 沈言
        冯皓 方予安 叶知秋 谢云帆 黄思琪 小满 唐可欣 宋时雨
        周天宇 杨启航 李沐阳 姜文静 温书宁 高子墨 何嘉树 吴欣怡
        陈泓宇 萧然 范若溪 胡文博 朱晓宇 曹云舒 汪星辰 于思齐
        程安 余清妍 潘佳宁 邵雨航 丁一鸣 魏嘉瑞 乔以宁 郑云飞
        罗晨 郭语桐 徐志远 陆宇轩 彭博 钟可心 余新月 田雨泽
        邓子瑜 康宁 许清越 苏明月 叶舟 杜佳琪 郝浩宇 方文静
        刘幸 张舒然 陈昊 林梦溪 韩致远 王雅琪 赵一诺 马明哲
        周辰 何书言 李明远 郑雨欣 王若晴 董泽宇 蔡星宇 许浩
    `)
	var members []string
	if mode == model.ModeTeam {
		b.Title = "2026 年大学生程序设计竞赛（校赛决赛）"
		members = names
		names = strings.Fields("南山夜航 山城漫游 递归出口 一颗气球 长江边上 二分答案 星河入梦 最后一分钟 橙子汽水 写完就走 蓝桥 夜行巴士")
	}
	rng := rand.New(rand.NewPCG(2026, 51))
	first := make([]*model.Cell, len(tasks))
	for i, name := range names {
		player := model.Player{ID: fmt.Sprintf("p%03d", i+1), Name: name, Rank: -1, Cells: make([]*model.Cell, len(tasks))}
		if members != nil {
			player.Members = members[3*i : 3*i+3]
		} else {
			player.Group = [...]string{"新生", "高年级"}[i%2]
		}
		if i%11 == 7 {
			player.Rank = 0
		}

		for p, t := range tasks {
			// Generate every attempt before filtering by time, so refreshing never rerolls a player.
			level := (i+1)*(65+rng.IntN(90))/100 + rng.IntN(4)
			solve := t.strength > 0 && level <= t.strength
			if !solve && (level > t.strength+1+rng.IntN(22) || rng.IntN(2) == 0) {
				continue
			}
			finish := rng.IntN(50)
			if solve {
				finish += t.earliest + level*(235-t.earliest)/t.strength
			} else {
				finish += 50 * (1 + rng.IntN(5))
			}
			attempts := 1 + rng.IntN(3)*rng.IntN(3)
			for j := 1; j <= attempts; j++ {
				sec := finish*60*j/attempts + rng.IntN(60)
				if b.Start+int64(sec) > now.Unix() {
					continue
				}
				if player.Cells[p] == nil {
					player.Cells[p] = &model.Cell{Seconds: -1}
				}
				cell := player.Cells[p]
				if !b.Unlocked && b.Start+int64(sec) > b.Freeze {
					cell.Pending++
					continue
				}
				cell.Seconds = sec
				verdict := "Accept"
				if !solve || j < attempts {
					verdict = [...]string{"WA", "TLE", "RE", "WA", "MLE"}[(i+p+j)%5]
				}
				player.Records = append(player.Records, model.Submission{Problem: p, Seconds: sec, Verdict: verdict, Language: [...]string{"C++", "Python 3", "Java", "C++", "C"}[i%5]})
				if verdict != "Accept" {
					cell.Wrong++
					continue
				}
				cell.AC = true
				if first[p] == nil || first[p].Seconds > sec {
					first[p] = cell
				}
			}
		}
		b.Players = append(b.Players, player)
	}
	for _, c := range first {
		if c != nil {
			c.First = true
		}
	}
	b.RankVisible()
	return b
}
