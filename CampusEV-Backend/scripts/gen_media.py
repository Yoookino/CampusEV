#!/usr/bin/env python3
"""Generate CampusEV seed images stored by the API server."""

from __future__ import annotations

import os
from PIL import Image, ImageDraw, ImageFilter, ImageFont

ROOT = os.path.abspath(os.path.join(os.path.dirname(__file__), ".."))
OUT = os.path.join(ROOT, "web", "media")


def font(size: int) -> ImageFont.ImageFont:
    for path in (
        "/System/Library/Fonts/PingFang.ttc",
        "/System/Library/Fonts/STHeiti Light.ttc",
        "/Library/Fonts/Arial Unicode.ttf",
    ):
        if os.path.exists(path):
            try:
                return ImageFont.truetype(path, size)
            except OSError:
                continue
    return ImageFont.load_default()


def lerp(a, b, t):
    return int(a + (b - a) * t)


def gradient(size, c1, c2, vertical=True):
    w, h = size
    img = Image.new("RGB", size, c1)
    px = img.load()
    span = h - 1 if vertical else w - 1
    for i in range(h if vertical else w):
        t = i / max(span, 1)
        color = tuple(lerp(c1[k], c2[k], t) for k in range(3))
        if vertical:
            for x in range(w):
                px[x, i] = color
        else:
            for y in range(h):
                px[i, y] = color
    return img


def rounded_rect(draw, box, radius, fill):
    draw.rounded_rectangle(box, radius=radius, fill=fill)


def scooter(draw, x, y, scale, body, accent, seat="#1F2933"):
    s = scale
    # wheels
    draw.ellipse((x, y + 78 * s, x + 46 * s, y + 124 * s), fill="#1B2420")
    draw.ellipse((x + 8 * s, y + 86 * s, x + 38 * s, y + 116 * s), fill="#D9E4DE")
    draw.ellipse((x + 118 * s, y + 78 * s, x + 164 * s, y + 124 * s), fill="#1B2420")
    draw.ellipse((x + 126 * s, y + 86 * s, x + 156 * s, y + 116 * s), fill="#D9E4DE")
    # deck / body
    rounded_rect(draw, (x + 28 * s, y + 58 * s, x + 138 * s, y + 92 * s), 16 * s, body)
    rounded_rect(draw, (x + 96 * s, y + 28 * s, x + 128 * s, y + 78 * s), 10 * s, body)
    # stem and handle
    draw.rectangle((x + 118 * s, y + 8 * s, x + 128 * s, y + 58 * s), fill=accent)
    draw.rounded_rectangle((x + 96 * s, y + 4 * s, x + 150 * s, y + 16 * s), radius=6 * s, fill=accent)
    # seat
    rounded_rect(draw, (x + 48 * s, y + 42 * s, x + 96 * s, y + 62 * s), 8 * s, seat)
    # light
    draw.ellipse((x + 132 * s, y + 36 * s, x + 146 * s, y + 50 * s), fill="#F4F1C9")


def save(img: Image.Image, name: str):
    os.makedirs(OUT, exist_ok=True)
    path = os.path.join(OUT, name)
    img.convert("RGB").save(path, "JPEG", quality=88, optimize=True)
    print("wrote", path)


def bike_card(filename, title, subtitle, bg1, bg2, body, accent):
    img = gradient((960, 720), bg1, bg2)
    overlay = Image.new("RGBA", img.size, (255, 255, 255, 0))
    d = ImageDraw.Draw(overlay)
    d.ellipse((620, -80, 1080, 380), fill=(255, 255, 255, 40))
    d.ellipse((-120, 420, 280, 820), fill=(18, 183, 106, 36))
    img = Image.alpha_composite(img.convert("RGBA"), overlay).convert("RGB")
    draw = ImageDraw.Draw(img)
    scooter(draw, 250, 250, 2.4, body, accent)
    draw.text((48, 48), title, font=font(54), fill="#10231C")
    draw.text((48, 118), subtitle, font=font(28), fill="#3F5A4E")
    save(img, filename)


def station_card(filename, title, subtitle, sky, ground, pile="#12B76A"):
    img = gradient((1280, 720), sky, (230, 242, 236))
    draw = ImageDraw.Draw(img)
    draw.rectangle((0, 430, 1280, 720), fill=ground)
    draw.polygon([(0, 430), (220, 300), (460, 430)], fill=(90, 122, 108))
    draw.polygon([(380, 430), (640, 250), (920, 430)], fill=(74, 108, 94))
    draw.rectangle((980, 250, 1180, 430), fill=(214, 226, 220))
    for i, x in enumerate((180, 420, 660, 900)):
        rounded_rect(draw, (x, 360, x + 70, 560), 12, "#14352A")
        rounded_rect(draw, (x + 12, 378, x + 58, 470), 8, pile)
        draw.rectangle((x + 28, 470, x + 42, 530), fill="#9BE15D")
        scooter(draw, x - 40, 500, 0.85, "#F4FBF7" if i % 2 == 0 else "#1F3D32", pile)
    draw.text((48, 42), title, font=font(52), fill="#10231C")
    draw.text((48, 110), subtitle, font=font(28), fill="#345246")
    save(img, filename)


def learn_card(filename, title, subtitle, c1, c2):
    img = gradient((1280, 720), c1, c2, vertical=False)
    draw = ImageDraw.Draw(img)
    rounded_rect(draw, (70, 90, 1210, 630), 36, (255, 255, 255))
    scooter(draw, 760, 280, 1.8, "#E7F8EF", "#12B76A")
    draw.text((120, 180), title, font=font(56), fill="#10231C")
    draw.text((120, 270), subtitle, font=font(30), fill="#4B675B")
    draw.rounded_rectangle((120, 360, 360, 420), radius=24, fill="#12B76A")
    draw.text((148, 372), "信用学习", font=font(28), fill="white")
    save(img, filename)


def avatar():
    img = Image.new("RGB", (512, 512), "#0B3B2E")
    draw = ImageDraw.Draw(img)
    draw.ellipse((36, 36, 476, 476), fill="#12B76A")
    draw.ellipse((156, 110, 356, 310), fill="#F4E2C8")
    draw.pieslice((120, 300, 392, 560), 200, 340, fill="#14382C")
    draw.ellipse((196, 188, 226, 218), fill="#10231C")
    draw.ellipse((286, 188, 316, 218), fill="#10231C")
    draw.arc((214, 220, 298, 280), 20, 160, fill="#10231C", width=6)
    save(img, "avatar-default.jpg")


def banner():
    img = gradient((1600, 720), (11, 59, 46), (18, 183, 106), vertical=False)
    draw = ImageDraw.Draw(img)
    draw.ellipse((1100, -80, 1700, 420), fill=(155, 225, 93))
    for i, x in enumerate((180, 430, 680, 930)):
        scooter(draw, x, 300, 1.35, "#F7FBF8" if i % 2 == 0 else "#12382C", "#9BE15D")
    draw.text((72, 70), "校园电驴", font=font(72), fill="white")
    draw.text((72, 168), "阳光学院共享电动车", font=font(36), fill="#E7F8EF")
    save(img, "banner-campus.jpg")


def main():
    bikes = [
        ("bike-yadi.jpg", "雅迪", "校园共享 · 冠能系列", (232, 247, 239), (184, 224, 204), "#F4FBF7", "#12B76A"),
        ("bike-aima.jpg", "爱玛", "轻便通勤 · 校内骑行", (236, 244, 255), (196, 216, 242), "#F7FBFF", "#3B82F6"),
        ("bike-tailg.jpg", "台铃", "稳行耐用 · 日常代步", (245, 241, 232), (220, 208, 186), "#FFF9EE", "#C9842A"),
        ("bike-ninebot.jpg", "九号", "智能出行 · 校园穿梭", (234, 236, 240), (188, 194, 204), "#2B3138", "#9BE15D"),
        ("bike-niu.jpg", "小牛", "清新配色 · 短途骑行", (232, 250, 244), (176, 226, 210), "#D8F6EA", "#0B8F55"),
        ("bike-luyuan.jpg", "绿源", "节能耐用 · 校园车队", (230, 244, 232), (164, 206, 176), "#1F4A38", "#9BE15D"),
    ]
    for item in bikes:
        bike_card(*item)
    station_card("station-east.jpg", "东门充电站", "阳光学院校本部", (186, 220, 232), (168, 196, 176))
    station_card("station-library.jpg", "图书馆充电站", "安静便捷的补能点", (198, 214, 236), (176, 190, 168), "#3B82F6")
    station_card("station-coast.jpg", "滨海教学楼充电站", "滨海校区教学区", (168, 214, 228), (154, 188, 176), "#0B8F55")
    station_card("station-dorm.jpg", "学生公寓充电站", "宿舍区夜间补能", (214, 196, 176), (168, 154, 138), "#FF8A3D")
    learn_card("learn-safety.jpg", "安全骑行第一课", "头盔佩戴与起步检查", (232, 247, 239), (186, 224, 204))
    learn_card("learn-rules.jpg", "校园规范骑行", "礼让行人，按道行驶", (232, 240, 255), (196, 214, 242))
    learn_card("learn-accident.jpg", "事故预防与应急", "刹车灯具检查与处置", (255, 241, 230), (242, 214, 186))
    avatar()
    banner()


if __name__ == "__main__":
    main()
