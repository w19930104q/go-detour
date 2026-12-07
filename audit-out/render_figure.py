#!/usr/bin/env python3
import json
import math
from pathlib import Path

ROOT = Path(__file__).resolve().parent
BASE = json.loads((ROOT / "base-fine" / "layers.json").read_text())
BUDGET = json.loads((ROOT / "budget-pad005-cs25" / "layers.json").read_text())


def poly(layers, case, layer):
    for p in layers:
        if p.get("case") == case and p.get("layer") == layer:
            return [(q["x"], q["z"]) for q in p["points"]]
    raise KeyError((case, layer))


ORIG = [(0, 0), (20, 0), (20, 20), (14, 20), (14, 6), (0, 6)]
E = (14.0, 6.0)


def esc(s):
    return str(s).replace("&", "&amp;").replace("<", "&lt;").replace(">", "&gt;")


class SVG:
    def __init__(self, w, h):
        self.w, self.h = w, h
        self.parts = [f'<svg xmlns="http://www.w3.org/2000/svg" width="{w}" height="{h}" viewBox="0 0 {w} {h}" font-family="Arial, \'Noto Sans CJK SC\', sans-serif">']
        self.parts.append('<rect width="100%" height="100%" fill="white"/>')

    def text(self, x, y, s, size=13, fill="#222", weight="normal", anchor="start"):
        self.parts.append(f'<text x="{x:.1f}" y="{y:.1f}" font-size="{size}" fill="{fill}" font-weight="{weight}" text-anchor="{anchor}">{esc(s)}</text>')

    def line(self, x1, y1, x2, y2, stroke, width=1, dash=None, opacity=1):
        d = f' stroke-dasharray="{dash}"' if dash else ""
        self.parts.append(f'<line x1="{x1:.2f}" y1="{y1:.2f}" x2="{x2:.2f}" y2="{y2:.2f}" stroke="{stroke}" stroke-width="{width}"{d} opacity="{opacity}"/>')

    def circle(self, x, y, r, fill, stroke="none", width=1, opacity=1):
        self.parts.append(f'<circle cx="{x:.2f}" cy="{y:.2f}" r="{r}" fill="{fill}" stroke="{stroke}" stroke-width="{width}" opacity="{opacity}"/>')

    def rect(self, x, y, w, h, fill="none", stroke="#ccc", width=1):
        self.parts.append(f'<rect x="{x}" y="{y}" width="{w}" height="{h}" fill="{fill}" stroke="{stroke}" stroke-width="{width}"/>')

    def path(self, points, ox, oy, scale, fill, stroke, width=1.5, close=True, opacity=1, dash=None):
        d = "M " + " L ".join(f"{ox + x*scale:.2f},{oy + z*scale:.2f}" for x, z in points)
        if close:
            d += " Z"
        da = f' stroke-dasharray="{dash}"' if dash else ""
        self.parts.append(f'<path d="{d}" fill="{fill}" stroke="{stroke}" stroke-width="{width}"{da} opacity="{opacity}" stroke-linejoin="round" stroke-linecap="round"/>')

    def save(self, name):
        self.parts.append("</svg>")
        (ROOT / name).write_text("\n".join(self.parts))


def arc_points(cx, cz, r, n=40):
    return [(cx + r * math.cos(math.pi * 0.5 * i / n), cz - r * math.sin(math.pi * 0.5 * i / n)) for i in range(n + 1)]


def overview():
    svg = SVG(1360, 430)
    titles = [
        "1  原几何：L 形地板与 r=0.75 内角约束",
        "2  离散可走域 cs=0.5 / R=2 / e=0.2 格",
        "3  离散可走域 cs=0.25 / R=3 / e=0.2 格",
        "4  最终轮廓：激进简化 vs 增加预算垫",
    ]
    scale = 13.0
    for i, title in enumerate(titles):
        ox = 40 + i * 330
        oy = 70
        svg.text(ox, 38, title, 14, "#111", "bold")
        svg.rect(ox, oy, 260, 260, "#fff", "#d0d0d0")
        svg.path(ORIG, ox, oy, scale, "#f1f1f1", "#777", 1.6)
        ex, ey = ox + E[0] * scale, oy + E[1] * scale
        svg.circle(ex, ey, 4, "#111")
        svg.text(ex + 7, ey - 7, "内角 E(14,6)", 11, "#111")

    # Panel 1 exact arc and representative route points.
    ox, oy = 40, 70
    svg.path(arc_points(*E, 0.75), ox, oy, scale, "none", "#1f5fbf", 2.2, False, 1, "5 3")
    for p, label in [((10, 3), "起点(10,3)"), ((17, 13), "终点(17,13)")]:
        x, y = ox + p[0] * scale, oy + p[1] * scale
        svg.circle(x, y, 4, "#1f7a3a")
        svg.text(x + 6, y + 4, label, 10, "#1f7a3a")
    svg.text(ox + 8, oy + 246, "蓝虚线：内角处 r=0.75 的理论临界弧", 11, "#1f5fbf")

    # Panel 2 coarse discrete.
    ox, oy = 370, 70
    p = poly(BASE, "s1_cs0.5_e0.2", "discrete")
    svg.path(p, ox, oy, scale, "#dcefe2", "#1a7f37", 1.7)
    wx, wy = ox + 14.5 * scale, oy + 5.0 * scale
    svg.circle(wx, wy, 4.5, "#1a7f37", "white", 1)
    svg.text(wx + 8, wy - 8, "最小余量 +0.368 m", 11, "#1a7f37", "bold")
    svg.text(ox + 8, oy + 246, "ceil(0.75/0.5)=2；格化收缩偏保守", 11, "#333")

    # Panel 3 fine discrete.
    ox, oy = 700, 70
    p = poly(BASE, "s1_cs0.25_e0.2", "discrete")
    svg.path(p, ox, oy, scale, "#f7e5d2", "#b35900", 1.5)
    wx, wy = ox + 14.5 * scale, oy + 5.5 * scale
    svg.circle(wx, wy, 4.5, "#d1242f", "white", 1)
    svg.text(wx - 8, wy - 10, "梯级顶点 d=0.707 < r", 11, "#d1242f", "bold", "end")
    svg.text(wx - 8, wy + 10, "余量 -0.043 m", 11, "#d1242f", "bold", "end")
    svg.text(ox + 8, oy + 246, "ceil(0.75/0.25)=3；加密后内角仍欠收缩", 11, "#333")

    # Panel 4 aggressive final and budgeted.
    ox, oy = 1030, 70
    red = poly(BASE, "s1_cs0.25_e3", "final-contour")
    blue = poly(BUDGET, "s1_cs0.25_e0.2", "discrete")
    svg.path(red, ox, oy, scale, "#f8d7da", "#d1242f", 2.2)
    svg.path(blue, ox, oy, scale, "#dce8f8", "#1f5fbf", 2.0)
    svg.circle(ox + 14.3027 * scale, oy + 5.9834 * scale, 4, "#d1242f")
    svg.circle(ox + 14.5 * scale, oy + 5.25 * scale, 4.5, "#1f5fbf", "white", 1)
    svg.text(ox + 10, oy + 232, "红：e=3 格，最终余量 -0.447 m", 11, "#d1242f", "bold")
    svg.text(ox + 10, oy + 248, "蓝：cs=.25 + R=4 预算垫，余量 +0.151 m", 11, "#1f5fbf", "bold")

    svg.text(40, 382, "验证口径：原几何为精确六边 L；离散层取侵蚀后原始轮廓；最终层取 BuildPolyMesh 后的多边形并在同一 XZ 坐标中做距离/包含检查。", 12, "#444")
    svg.text(40, 405, "所有数值由 cmd/safetyaudit 调用仓库内 Recast 管线生成；5 mm 复核与 20 mm 结果一致到三位小数。", 12, "#444")
    svg.save("strategy-overview.svg")


def zoom():
    svg = SVG(760, 560)
    ox, oy, s = 90.0, 90.0, 230.0
    xmin, zmin, xmax, zmax = 13.55, 4.55, 15.45, 6.45
    w = (xmax - xmin) * s
    h = (zmax - zmin) * s
    svg.text(40, 38, "内角 E 局部放大：网格阶梯、轮廓弦与安全弧", 18, "#111", "bold")

    def tr(p):
        return (ox + (p[0] - xmin) * s, oy + (p[1] - zmin) * s)

    # Clip original floor to zoom window.
    svg.parts.append(f'<defs><clipPath id="zoomclip"><rect x="{ox}" y="{oy}" width="{w}" height="{h}"/></clipPath></defs>')
    svg.rect(ox, oy, w, h, "#f6f6f6", "#bbb", 1)
    d = "M " + " L ".join(f"{tr(p)[0]:.2f},{tr(p)[1]:.2f}" for p in ORIG) + " Z"
    svg.parts.append(f'<path d="{d}" fill="#e9e9e9" stroke="none" clip-path="url(#zoomclip)"/>')
    # Exact boundary rays around E.
    for a, b in [((13.55, 6), E), (E, (14, 6.45))]:
        x1, y1 = tr(a)
        x2, y2 = tr(b)
        svg.line(x1, y1, x2, y2, "#333", 3)
    # Exact safe arc.
    arc = [tr(p) for p in arc_points(*E, 0.75, 60)]
    d = "M " + " L ".join(f"{x:.2f},{y:.2f}" for x, y in arc)
    svg.parts.append(f'<path d="{d}" fill="none" stroke="#1f5fbf" stroke-width="2.5" stroke-dasharray="7 4"/>')

    def draw_case(points, color, width, dash=None):
        pts = [tr(p) for p in points]
        d = "M " + " L ".join(f"{x:.2f},{y:.2f}" for x, y in pts)
        da = f' stroke-dasharray="{dash}"' if dash else ""
        svg.parts.append(f'<path d="{d}" fill="none" stroke="{color}" stroke-width="{width}"{da} stroke-linejoin="round" stroke-linecap="round" clip-path="url(#zoomclip)"/>')

    draw_case(poly(BASE, "s1_cs0.5_e0.2", "discrete"), "#1a7f37", 3.2)
    draw_case(poly(BASE, "s1_cs0.25_e0.2", "discrete"), "#b35900", 3.0)
    draw_case(poly(BUDGET, "s1_cs0.25_e0.2", "discrete"), "#1f5fbf", 3.2)
    draw_case(poly(BASE, "s1_cs0.25_e3", "final-contour"), "#d1242f", 3.0)
    draw_case(poly(BASE, "s1_cs0.25_e1.3", "final-contour"), "#7a3db8", 2.6, "8 4")

    ex, ey = tr(E)
    svg.circle(ex, ey, 5, "#111")
    svg.text(ex + 8, ey - 8, "E(14,6)", 14, "#111", "bold")
    for p, color, label, dx, dy in [
        ((14.5, 5.5), "#d1242f", "cs.25 R3 梯级顶点 -0.043", 10, 18),
        ((14.5, 5.25), "#1f5fbf", "cs.25 R4 预算垫 +0.151", 10, -12),
        ((14.5, 5.0), "#1a7f37", "cs.5 R2 +0.368", 10, -12),
    ]:
        x, y = tr(p)
        svg.circle(x, y, 5, color, "white", 1.5)
        svg.text(x + dx, y + dy, label, 12, color, "bold")

    legend_x = 560
    legend_y = 105
    svg.text(legend_x, legend_y - 20, "图例", 15, "#111", "bold")
    items = [
        ("#1f5fbf", "蓝虚线：r=0.75 理论弧", False),
        ("#1a7f37", "绿：cs=.5, R=2", False),
        ("#b35900", "橙：cs=.25, R=3 原始离散", False),
        ("#1f5fbf", "蓝实线：cs=.25, R=4 预算", False),
        ("#d1242f", "红：e=3 格最终弦", False),
        ("#7a3db8", "紫虚线：e=1.3 格最终弦", True),
    ]
    for i, (color, label, dash) in enumerate(items):
        y = legend_y + i * 42
        svg.line(legend_x, y - 4, legend_x + 34, y - 4, color, 4, "7 4" if dash else None)
        svg.text(legend_x + 44, y, label, 12.5, "#222")
    svg.text(40, 520, "注意：轮廓简化端点来自离散边界，但连接弦可切过内角；加密只改变梯级分辨率，不自动保证圆半径约束。", 13, "#444")
    svg.save("inner-corner-zoom.svg")


if __name__ == "__main__":
    overview()
    zoom()
    print("wrote strategy-overview.svg and inner-corner-zoom.svg")
