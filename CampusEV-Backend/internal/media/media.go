package media

import (
	"io/fs"
	"os"
	"path/filepath"

	"campus-ev/web"
)

const SeedDir = "uploads/seed"

func EnsureSeedFiles() error {
	if err := os.MkdirAll(SeedDir, 0755); err != nil {
		return err
	}
	entries, err := fs.ReadDir(web.Media, "media")
	if err != nil {
		return err
	}
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		name := e.Name()
		ext := filepath.Ext(name)
		if ext != ".jpg" && ext != ".jpeg" && ext != ".png" && ext != ".webp" {
			continue
		}
		data, err := web.Media.ReadFile("media/" + name)
		if err != nil {
			return err
		}
		dst := filepath.Join(SeedDir, name)
		if err := os.WriteFile(dst, data, 0644); err != nil {
			return err
		}
	}
	return nil
}

func SeedPath(name string) string {
	return "/uploads/seed/" + name
}

func BrandImage(brand string) string {
	switch brand {
	case "雅迪":
		return SeedPath("bike-yadi.jpg")
	case "爱玛":
		return SeedPath("bike-aima.jpg")
	case "台铃":
		return SeedPath("bike-tailg.jpg")
	case "九号":
		return SeedPath("bike-ninebot.jpg")
	case "小牛":
		return SeedPath("bike-niu.jpg")
	case "绿源":
		return SeedPath("bike-luyuan.jpg")
	default:
		return SeedPath("bike-yadi.jpg")
	}
}

func StationImage(name string) string {
	switch name {
	case "阳光学院东门充电站":
		return SeedPath("station-east.jpg")
	case "图书馆充电站":
		return SeedPath("station-library.jpg")
	case "滨海教学楼充电站":
		return SeedPath("station-coast.jpg")
	case "学生公寓充电站":
		return SeedPath("station-dorm.jpg")
	default:
		return SeedPath("station-east.jpg")
	}
}

func LearnCover(title string) string {
	switch title {
	case "安全骑行第一课":
		return SeedPath("learn-safety.jpg")
	case "校园电动车规范骑行":
		return SeedPath("learn-rules.jpg")
	case "事故预防与应急处理":
		return SeedPath("learn-accident.jpg")
	default:
		return SeedPath("learn-safety.jpg")
	}
}
