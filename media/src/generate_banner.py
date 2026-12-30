#!/usr/bin/env python3
"""Generate media/banner.svg, the README banner.

    python3 media/src/generate_banner.py

Standard library only. The picture is a pixel t-rex in a beret, painting a
terminal on an easel, inside a terminal window. The picture is drawn on one grid
of PIXEL-sized squares; edit the drawings below to change it.

Type is drawn as outlines, because GitHub shows README images without web
fonts. The outlines at the end of this file are from Inter 4.1, copyright The
Inter Project Authors (https://github.com/rsms/inter), and JetBrains Mono 2.304,
copyright The JetBrains Mono Project Authors
(https://github.com/JetBrains/JetBrainsMono), both SIL Open Font License 1.1.
Only the characters used here are included.
"""

from pathlib import Path

OUT = Path(__file__).resolve().parents[1] / "banner.svg"

NAME = "HexRex"
TAGLINE = "Terminal theme manager for Rex"
THEMES = "670+ themes"
KEYS = ("↑↓ browse", "Enter use", "Esc leave")  # as in the app
SCENE = "A pixel-art t-rex with a beret and a curled mustache paints a terminal on an easel."

# Dracula, https://draculatheme.com
BACKGROUND, FOREGROUND = "#282A36", "#F8F8F2"
COMMENT, PURPLE, PINK, GREEN = "#6272A4", "#BD93F9", "#FF79C6", "#50FA7B"
CYAN, ORANGE, RED, YELLOW = "#8BE9FD", "#FFB86C", "#FF5555", "#F1FA8C"
# Three shades of our own: easel wood, its back leg, and the fold of the beret.
WOOD, UMBER, MAROON = "#B9764A", "#7D4F38", "#B93A46"
# And two for the window: its bars, and the quiet text on them.
BAR, MUTED = "#1E1F29", "#A3ABCB"

W, H = 1280, 396
MARGIN = 48
PROMPT_BASELINE = 102
BASELINE = 246  # of the name
TITLE_SIZE = 150
TAGLINE_BASELINE = 299
GROUND = 340
TITLE_BAR, STATUS_BAR = 40, 34  # heights
CORNER = 16

PIXEL = 6
COLUMNS = 95  # width of the picture, in pixels

COLORS = {
    "#": PURPLE, "k": BACKGROUND, "w": FOREGROUND, "c": COMMENT, "p": PINK, "g": GREEN,
    "b": CYAN, "o": ORANGE, "r": RED, "y": YELLOW, "m": MAROON,
}

# Each drawing is placed by its top left corner: (column, rows above the ground).
REX = (0, 42, """
.......................####################...
.....................########################.
....................##########################
....................######kkw#################
....................######kkk#################
....................######kkk#################
....................##########################
....................##########################
....................##########################
....................##########################
....................##########################
....................##########################
....................##########################
....................#########################.
....................##############............
....................######################....
...................######################.....
##................###############.............
##...............################.............
###.............##################............
####..........#####################...........
#####........######################...........
#######....########################...........
###################################...........
.##################################...........
.##################################...........
..#################################...........
...###############################............
....##############################............
.....############################.............
......##########################..............
........#######################...............
.........#####################................
..........###################.................
...........#######..########..................
...........######....######...................
...........#####.....#####....................
...........####.......####....................
...........###........####....................
...........###........####....................
...........######.....#######.................
...........######.....#######.................
""")

BERET = (15, 47, """
...............rr...........
........rrrrrrrrrrrrrr......
....rrrrrrrrrrrrrrrrrrrr....
..rrrrrrrrrrrrrrrrrrrrrrr...
.rrrrrrrrrrrrrrrrrrrrrrrr...
.rrrrrrrrrrrrrrrrrrrrrrr....
..rrrmmmmmmmmmmmmmmmmmm.....
""")

MUSTACHE = (28, 35, """
.kk...........kk.
k...............k
k....kkk.kkk....k
kk.kkkkkkkkkkk.kk
.kkkkkkk.kkkkkkk.
..kkkk.....kkkk..
""")

ARMS = (28, 23, """
..........###...
.....########...
##############..
.#############..
..........###...
................
................
................
................
...########.....
..##########....
.###########....
..##########....
""")

PALETTE = (38, 17, """
.....oo...ooooooo..
..oooooo.ooooooooo.
.oooooooorrrooggggo
ooookkkkorrrooggggo
ooookkkkooooooooooo
oooo###koppppoobbbo
oooo###koppppoobbbo
.oooooooooooooooooo
.##oooooowwwwooooo.
..##oooooowwwwooo..
.......oooooooo....
""")

DOTS = (66, 40, """
rr.yy.gg
rr.yy.gg
""")

PAINTING = (67, 35, """
gg..wwwwwwwwwww
gg..wwwwwwwwwww
...............
...............
bbbbbbb..oooooo
bbbbbbb..oooooo
...............
...............
.pppppppppppp..
pppppppppppp...
""")

EM = 2048  # Inter
MONO_EM = 1000  # JetBrains Mono


def set_type(font, text, x, y, size, color, tracking=0.0, em=EM):
    """Set one line of text with its baseline at y. Tracking is in ems."""
    pen, parts = 0, []
    for i, ch in enumerate(text):
        advance, outline = font["glyphs"][ch]
        if outline:
            parts.append(f'<path transform="translate({pen:g} 0)" d="{outline}"/>')
        if i + 1 < len(text):
            pen += advance + font["kerning"].get(text[i:i + 2], 0) + round(tracking * em)
        else:
            pen += advance
    scale = size / em
    return (f'<g fill="{color}" transform="translate({x:.2f} {y:.2f}) '
            f'scale({scale:.5f} -{scale:.5f})">' + "".join(parts) + "</g>")


def pixels(cells, color):
    """Fill a set of (column, height) cells, joining neighbors in a row into one bar."""
    left, runs = W - MARGIN - COLUMNS * PIXEL, []
    for x, y in sorted(cells, key=lambda c: (-c[1], c[0])):
        if runs and runs[-1][1] == y and runs[-1][0] + runs[-1][2] == x:
            runs[-1][2] += 1
        else:
            runs.append([x, y, 1])
    d = "".join(f"M{left + x * PIXEL} {GROUND - y * PIXEL}h{n * PIXEL}v{PIXEL}h{-n * PIXEL}z"
                for x, y, n in runs)
    return f'<path d="{d}" fill="{color}" shape-rendering="crispEdges"/>'


def block(columns, rows, color):
    return {(x, y): color for x in columns for y in rows}


def drawing(art):
    """Turn a drawing into {(column, height): color}. Height 1 stands on the ground."""
    left, top, rows = art
    return {(left + x, top - y): COLORS[c]
            for y, row in enumerate(rows.split()) for x, c in enumerate(row) if c != "."}


def stroke(start, end, thick, color):
    """A straight line that steps one pixel at a time, along its longer side."""
    (x0, y0), (x1, y1) = start, end
    steps, cells = max(abs(x1 - x0), abs(y1 - y0)), {}
    for i in range(steps + 1):
        x, y = x0 + round((x1 - x0) * i / steps), y0 + round((y1 - y0) * i / steps)
        for n in range(thick):
            cells[(x, y + n) if abs(x1 - x0) > abs(y1 - y0) else (x + n, y)] = color
    return cells


def easel():
    return {
        **block(range(76, 79), range(3, 48), UMBER),  # back leg and mast
        **stroke((66, 17), (61, 1), 3, WOOD),
        **stroke((86, 17), (91, 1), 3, WOOD),
        **block(range(62, 93), range(20, 45), FOREGROUND),  # canvas
        **block(range(65, 90), range(23, 42), BACKGROUND),  # the terminal on it
        **block(range(65, 90), range(38, 42), COMMENT),
        **drawing(DOTS),
        **drawing(PAINTING),
        **block(range(60, 95), range(18, 20), WOOD),  # ledge
    }


def brush():
    return {
        **stroke((41, 20), (55, 23), 2, YELLOW),
        **stroke((56, 24), (58, 24), 2, COMMENT),
        **stroke((59, 24), (62, 25), 3, WOOD),
        **stroke((63, 26), (67, 26), 2, PINK),
    }


def picture():
    """Later layers cover earlier ones."""
    scene = {
        **block(range(COLUMNS), (0,), COMMENT),
        **easel(),
        **drawing(REX), **drawing(BERET), **drawing(MUSTACHE),
        **brush(), **drawing(ARMS), **drawing(PALETTE),
    }
    return [pixels([c for c in scene if scene[c] == color], color)
            for color in dict.fromkeys(scene.values())]


def rect(x, y, width, height, color, corner=0):
    rounded = f' rx="{corner}"' if corner else ""
    return f'<rect x="{x:g}" y="{y:g}" width="{width:g}" height="{height:g}"{rounded} fill="{color}"/>'


def mono_width(text, size):
    return len(text) * size * MONO["glyphs"][" "][0] / MONO_EM


def mono(text, x, y, size, color, font=None):
    return set_type(font or MONO, text, x, y, size, color, em=MONO_EM)


def title_bar():
    tab, width = 112, 150
    lights = [f'<circle cx="{28 + i * 22}" cy="{TITLE_BAR / 2:g}" r="6.5" fill="{color}"/>'
              for i, color in enumerate((RED, YELLOW, GREEN))]
    return [
        rect(0, 0, W, TITLE_BAR, BAR),
        *lights,
        rect(tab, 8, width, TITLE_BAR, BACKGROUND, 7),  # runs on into the window
        mono("hexrex", tab + (width - mono_width("hexrex", 17)) / 2, 30, 17, FOREGROUND),
        mono("theme: Dracula", tab + width + 28, 30, 17, MUTED),
    ]


def prompt():
    size, y = 24, PROMPT_BASELINE
    step = mono_width(" ", size)
    return [
        mono("~", MARGIN, y, size, CYAN),
        mono("❯", MARGIN + 2 * step, y, size, PINK),
        mono("hexrex", MARGIN + 4 * step, y, size, FOREGROUND),
        rect(MARGIN + 10 * step + 3, y - 20, 12, 25, FOREGROUND),  # cursor
    ]


def status_bar():
    top, y, size = H - STATUS_BAR, H - 11, 17
    mode = MARGIN + mono_width("BROWSE", size) + 20
    parts = [
        rect(0, top, W, STATUS_BAR, BAR),
        rect(0, top, mode, STATUS_BAR, PURPLE),
        mono("BROWSE", MARGIN, y, size, BACKGROUND, MONO_BOLD),
        mono(THEMES, W - MARGIN - mono_width(THEMES, size), y, size, FOREGROUND),
    ]
    x = mode + 24
    for key in KEYS:
        parts.append(mono(key, x, y, size, MUTED))
        x += mono_width(key, size) + 30
    return parts


def banner():
    art = [
        *title_bar(),
        *prompt(),
        # The stem of the H starts inside its box; pull it out to the margin.
        set_type(BOLD, NAME, MARGIN - 8, BASELINE, TITLE_SIZE, FOREGROUND, -0.02),
        set_type(MEDIUM, TAGLINE, MARGIN - 1, TAGLINE_BASELINE, 34, FOREGROUND),
        *picture(),
        *status_bar(),
    ]

    body = "\n".join(art)
    return f"""<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 {W} {H}" width="{W}" height="{H}" role="img" aria-labelledby="title desc">
<title id="title">{NAME}</title>
<desc id="desc">{TAGLINE}. {SCENE}</desc>
<clipPath id="window"><rect width="{W}" height="{H}" rx="{CORNER}"/></clipPath>
<g clip-path="url(#window)">
<rect width="{W}" height="{H}" fill="{BACKGROUND}"/>
{body}
</g>
<rect x="1" y="1" width="{W - 2}" height="{H - 2}" rx="{CORNER - 1}" fill="none" stroke="{COMMENT}" stroke-width="2"/>
</svg>
"""


BOLD = {
    # character: (advance width, outline)
    "glyphs": {
        "H": (1471, "M111 0V1490H419V892H1052V1490H1359V0H1052V628H419V0Z"),
        "R": (1332, "M111 0V1490H707Q875 1490 997 1430Q1120 1371 1186 1261Q1253 1151 1253 1001Q1253 853 1182 745Q1112 637 987 579L1286 0H956L692 521Q691 521 689 521H419V0ZM419 768H689Q811 768 881 831Q952 895 952 1001Q952 1108 881 1171Q810 1234 688 1234H419Z"),
        "e": (1150, "M586 -24Q426 -24 307 47Q189 118 123 242Q58 367 58 527Q58 688 124 813Q191 938 308 1009Q425 1080 576 1080Q732 1080 848 1010Q965 941 1030 817Q1096 694 1096 533V454H345Q349 337 414 267Q479 197 595 197Q681 197 738 234Q796 271 816 332H1085Q1066 227 996 147Q926 67 820 21Q714 -24 586 -24ZM347 642H818Q807 741 744 798Q682 856 582 856Q483 856 421 798Q359 741 347 642Z"),
        "x": (1100, "M12 0 390 538 38 1056H360L453 908Q480 862 505 819Q530 776 555 733Q580 776 605 819Q631 862 659 908L754 1056H1071L715 545L1088 0H765L659 162Q630 210 604 254Q578 299 552 343Q525 299 498 254Q471 210 442 162L334 0Z"),
    },
    "kerning": {
        "Re": -51,
        "ex": -55,
    },
}

MEDIUM = {
    # character: (advance width, outline)
    "glyphs": {
        " ": (546, ""),
        "R": (1327, "M165 0V1490H699Q871 1490 986 1430Q1101 1370 1158 1264Q1215 1159 1215 1022Q1215 872 1147 762Q1079 653 943 602L1271 0H1012L710 563Q704 563 697 563H393V0ZM393 758H675Q839 758 912 828Q984 897 984 1022Q984 1148 911 1222Q838 1295 673 1295H393Z"),
        "T": (1337, "M90 1294V1490H1247V1294H784V0H555V1294Z"),
        "a": (1163, "M461 -25Q354 -25 268 14Q183 54 133 130Q83 206 83 316Q83 411 120 472Q157 534 219 570Q281 605 358 623Q434 641 513 650Q661 667 728 680Q795 692 795 751V757Q795 850 740 902Q686 953 581 953Q471 953 408 905Q345 857 322 800L115 854Q153 954 224 1015Q295 1076 386 1104Q478 1132 578 1132Q645 1132 721 1116Q797 1100 864 1058Q931 1017 973 940Q1015 863 1015 742V0H802V153H791Q758 87 678 31Q597 -25 461 -25ZM510 152Q599 152 663 188Q727 223 762 280Q796 337 796 403V546Q780 530 728 518Q675 507 617 499Q559 491 525 487Q432 474 366 436Q299 399 299 313Q299 233 358 192Q418 152 510 152Z"),
        "e": (1203, "M630 -23Q465 -23 345 48Q225 119 160 248Q96 377 96 551Q96 723 160 854Q223 985 339 1058Q455 1132 611 1132Q738 1132 852 1076Q967 1019 1038 896Q1110 772 1110 570V492H317Q323 330 409 244Q495 159 632 159Q724 159 790 199Q857 239 886 317L1093 268Q1053 137 931 57Q809 -23 630 -23ZM318 656H892Q880 788 810 869Q739 950 612 950Q480 950 404 864Q327 777 318 656Z"),
        "f": (777, "M702 1118V939H452V0H232V939H20V1118H232V1246Q232 1350 278 1420Q325 1490 400 1525Q476 1560 565 1560Q631 1560 678 1550Q726 1539 749 1530L698 1352Q682 1356 658 1362Q634 1368 600 1368Q521 1368 486 1329Q452 1290 452 1216V1118Z"),
        "g": (1269, "M616 -442Q422 -442 305 -371Q188 -300 141 -199L325 -112Q345 -144 378 -180Q412 -215 468 -240Q525 -265 615 -265Q742 -265 822 -204Q902 -144 902 -15V203H883Q863 166 828 123Q792 80 728 48Q665 17 563 17Q431 17 326 79Q220 141 158 262Q96 384 96 563Q96 741 158 868Q219 996 325 1064Q431 1132 566 1132Q669 1132 734 1098Q798 1063 834 1017Q871 971 890 936H906V1118H1121V-16Q1121 -163 1054 -257Q987 -351 873 -396Q759 -442 616 -442ZM614 200Q754 200 828 297Q903 394 903 566Q903 734 830 840Q756 945 614 945Q517 945 452 894Q386 844 354 758Q321 673 321 566Q321 402 396 301Q470 200 614 200Z"),
        "h": (1232, "M368 662V0H148V1490H366V917Q419 1028 504 1080Q589 1132 704 1132Q875 1132 980 1024Q1085 917 1085 710V0H864V683Q864 804 801 872Q738 940 628 940Q516 940 442 868Q368 795 368 662Z"),
        "i": (516, "M148 0V1118H368V0ZM259 1289Q202 1289 162 1327Q121 1365 121 1419Q121 1474 162 1512Q202 1550 259 1550Q316 1550 357 1512Q398 1474 398 1419Q398 1365 357 1327Q316 1289 259 1289Z"),
        "l": (516, "M368 1490V0H148V1490Z"),
        "m": (1819, "M148 0V1118H357L362 909Q405 1025 491 1081Q577 1137 677 1137Q786 1137 858 1075Q930 1013 963 902Q1005 1015 1102 1076Q1198 1137 1317 1137Q1416 1137 1496 1094Q1576 1051 1624 966Q1671 881 1671 754V0H1451V732Q1451 844 1388 894Q1326 944 1241 944Q1137 944 1078 880Q1018 816 1018 716V0H801V746Q801 836 744 890Q686 944 597 944Q505 944 436 880Q368 817 368 695V0Z"),
        "n": (1232, "M368 662V0H148V1118H358L359 903Q411 1021 498 1076Q586 1132 704 1132Q875 1132 980 1024Q1084 917 1084 710V0H864V683Q864 804 801 872Q738 940 628 940Q516 940 442 868Q368 795 368 662Z"),
        "o": (1237, "M618 -23Q461 -23 344 49Q226 121 161 250Q96 380 96 553Q96 727 161 858Q226 988 344 1060Q461 1132 618 1132Q776 1132 894 1060Q1011 988 1076 858Q1141 727 1141 553Q1141 380 1076 250Q1011 121 894 49Q776 -23 618 -23ZM618 163Q720 163 786 216Q853 270 886 358Q918 447 918 553Q918 660 886 750Q853 839 786 892Q720 946 618 946Q517 946 451 892Q385 839 352 750Q320 660 320 553Q320 447 352 358Q385 270 451 216Q517 163 618 163Z"),
        "r": (792, "M148 0V1118H361V938H373Q403 1029 480 1082Q558 1134 656 1134Q677 1134 704 1132Q732 1130 749 1128V918Q737 921 703 926Q669 930 634 930Q519 930 444 860Q368 789 368 679V0Z"),
        "t": (697, "M626 1118V939H403V302Q403 235 432 204Q460 172 525 172Q543 172 570 176Q598 180 618 184L657 8Q622 -4 582 -10Q541 -15 503 -15Q351 -15 267 64Q183 142 183 284V939H20V1118H183V1384H403V1118Z"),
        "x": (1141, "M57 0 439 574 80 1118H328L454 915Q490 856 519 802Q548 747 575 696Q602 747 630 802Q657 856 694 915L823 1118H1067L703 566L1084 0H837L687 238Q652 294 624 346Q595 398 568 448Q543 398 516 346Q489 294 454 238L302 0Z"),
    },
    "kerning": {
        "Re": -28,
        "Te": -160,
        "ex": -44,
        "fo": -55,
        "rm": 26,
        "th": 2,
    },
}

MONO = {
    # character: (advance width, outline)
    "glyphs": {
        " ": (600, ""),
        "+": (600, "M251 94V286H64V375H251V566H349V375H537V286H349V94Z"),
        "0": (600, "M300 -10Q197 -10 137 48Q77 107 77 206V524Q77 623 137 682Q197 740 300 740Q403 740 463 682Q523 623 523 524V206Q523 141 496 92Q468 44 418 17Q368 -10 300 -10ZM300 75Q358 75 393 112Q428 148 428 206V524Q428 582 393 618Q358 655 300 655Q242 655 207 618Q172 582 172 524V206Q172 148 207 112Q242 75 300 75ZM300 309Q272 309 256 324Q239 340 239 368Q239 396 256 410Q272 425 300 425Q328 425 345 410Q362 396 362 368Q362 340 345 324Q328 309 300 309Z"),
        "6": (600, "M301 -10Q229 -10 175 20Q121 49 91 102Q61 155 61 225Q61 272 80 324Q98 376 129 431L295 730H406L224 415L227 413Q240 430 266 440Q293 450 326 450Q389 450 437 422Q485 394 512 344Q539 294 539 227Q539 156 509 103Q479 50 426 20Q372 -10 301 -10ZM300 77Q363 77 402 118Q440 159 440 225Q440 292 402 333Q363 374 300 374Q237 374 198 333Q160 292 160 225Q160 159 198 118Q237 77 300 77Z"),
        "7": (600, "M182 0 444 641H177V523H78V730H550V639L290 0Z"),
        ":": (600, "M300 407Q258 407 236 428Q214 449 214 484Q214 518 236 539Q258 560 300 560Q342 560 364 539Q386 518 386 484Q386 449 364 428Q342 407 300 407ZM300 -10Q258 -10 236 11Q214 32 214 66Q214 101 236 122Q258 143 300 143Q342 143 364 122Q386 101 386 66Q386 32 364 11Q342 -10 300 -10Z"),
        "D": (600, "M88 0V730H284Q355 730 408 702Q460 675 489 626Q518 576 518 509V222Q518 155 489 105Q460 55 408 28Q355 0 284 0ZM187 88H284Q347 88 383 124Q419 160 419 222V509Q419 571 383 606Q347 642 284 642H187Z"),
        "E": (600, "M97 0V730H522V641H195V424H487V338H195V89H522V0Z"),
        "a": (600, "M249 -10Q164 -10 114 38Q65 85 65 162Q65 239 116 286Q168 333 252 333H413V375Q413 476 301 476Q251 476 220 458Q190 439 188 406H90Q95 473 151 516Q207 560 301 560Q402 560 457 512Q512 464 512 377V0H415V101H413Q406 50 362 20Q319 -10 249 -10ZM275 73Q338 73 376 104Q413 134 413 187V260H261Q218 260 192 234Q165 209 165 167Q165 124 194 98Q223 73 275 73Z"),
        "b": (600, "M337 -10Q275 -10 235 21Q195 52 186 107V0H88V730H187V572L185 444Q194 498 234 529Q275 560 337 560Q419 560 468 504Q517 449 517 354V196Q517 101 468 46Q419 -10 337 -10ZM302 76Q357 76 388 104Q418 133 418 197V353Q418 417 388 446Q357 474 302 474Q249 474 218 441Q187 408 187 348V202Q187 142 218 109Q249 76 302 76Z"),
        "c": (600, "M308 -10Q207 -10 146 46Q85 103 85 202V349Q85 447 146 504Q207 560 308 560Q405 560 464 508Q524 457 527 368H429Q426 418 394 446Q361 473 308 473Q251 473 218 440Q184 408 184 349V202Q184 142 218 110Q251 78 308 78Q362 78 394 105Q426 132 429 182H527Q524 93 464 42Q405 -10 308 -10Z"),
        "e": (600, "M300 -10Q201 -10 140 49Q80 108 80 210V340Q80 442 140 501Q201 560 300 560Q366 560 416 534Q465 507 492 460Q520 412 520 349V250H177V202Q177 142 210 108Q243 74 300 74Q348 74 379 92Q410 110 416 142H515Q505 72 446 31Q387 -10 300 -10ZM177 349V323H423V349Q423 412 391 446Q359 480 300 480Q241 480 209 446Q177 412 177 349Z"),
        "h": (600, "M88 0V730H187V550L186 445H187Q194 499 232 530Q271 560 334 560Q416 560 465 508Q514 456 514 368V0H415V353Q415 412 385 444Q355 476 303 476Q249 476 218 442Q187 409 187 349V0Z"),
        "l": (600, "M382 0Q307 0 262 44Q217 88 217 161V640H29V730H316V162Q316 129 334 110Q353 90 385 90H552V0Z"),
        "m": (600, "M57 0V550H141V475H144Q148 513 172 536Q197 560 235 560Q272 560 297 538Q322 516 333 479Q339 517 364 538Q389 560 427 560Q479 560 511 520Q543 481 543 418V0H453V417Q453 448 438 466Q422 485 396 485Q370 485 355 467Q340 449 340 417V0H260V417Q260 448 245 466Q230 485 204 485Q178 485 162 467Q147 449 147 417V0Z"),
        "n": (600, "M88 0V550H186V445H187Q194 499 232 530Q271 560 334 560Q416 560 465 508Q514 456 514 368V0H415V352Q415 412 385 444Q355 476 303 476Q249 476 218 442Q187 409 187 349V0Z"),
        "o": (600, "M300 -8Q199 -8 140 50Q80 108 80 212V338Q80 442 140 500Q199 558 300 558Q401 558 460 500Q520 442 520 338V212Q520 108 460 50Q401 -8 300 -8ZM300 79Q356 79 388 110Q421 142 421 203V347Q421 408 388 440Q356 471 300 471Q244 471 212 440Q179 408 179 347V203Q179 142 212 110Q244 79 300 79Z"),
        "r": (600, "M108 0V550H206V444H207Q215 498 254 529Q292 560 356 560Q441 560 488 508Q535 455 535 360V312H436V359Q436 474 323 474Q266 474 236 441Q207 408 207 347V0Z"),
        "s": (600, "M278 -8Q184 -8 132 34Q80 76 80 152H178Q178 116 204 96Q231 75 278 75H322Q371 75 398 96Q424 117 424 155Q424 222 358 230L210 251Q151 260 119 300Q87 339 87 402Q87 476 137 517Q187 558 277 558H321Q405 558 457 518Q509 478 512 412H412Q410 440 386 458Q362 477 321 477H277Q232 477 208 457Q183 437 183 403Q183 348 238 341L377 321Q520 302 520 155Q520 77 468 34Q417 -8 322 -8Z"),
        "t": (600, "M355 0Q284 0 242 41Q201 82 201 150V460H44V550H201V705H300V550H523V460H300V151Q300 124 316 107Q331 90 357 90H518V0Z"),
        "u": (600, "M299 -10Q202 -10 144 47Q86 104 86 202V550H185V202Q185 144 216 110Q246 77 299 77Q353 77 384 110Q415 144 415 202V550H514V202Q514 104 456 47Q397 -10 299 -10Z"),
        "v": (600, "M236 0 50 550H155L272 189Q282 157 290 126Q298 96 302 78Q306 96 313 126Q320 157 330 189L446 550H551L364 0Z"),
        "w": (600, "M116 0 27 550H111L165 175Q168 150 171 121Q174 92 175 74Q177 92 180 121Q183 150 187 175L253 550H347L413 175Q417 150 420 122Q424 93 426 74Q428 93 431 122Q434 150 437 175L493 550H573L480 0H374L313 370Q309 397 306 430Q302 463 300 482Q299 463 294 430Q290 397 286 370L223 0Z"),
        "x": (600, "M46 0 241 283 59 550H174L277 389Q284 377 290 364Q297 351 301 343Q304 351 310 364Q317 377 324 389L427 550H542L360 282L554 0H438L326 173Q319 184 312 198Q305 213 301 222Q296 213 289 198Q282 184 274 173L162 0Z"),
        "~": (600, "M66 255V327Q66 387 102 423Q139 459 199 459Q238 459 263 446Q288 432 306 412Q323 393 336 374Q350 354 364 340Q379 327 400 327Q444 327 444 379V450H535V378Q535 319 498 282Q461 246 401 246Q362 246 337 260Q312 273 294 292Q277 312 264 332Q250 351 236 364Q221 378 201 378Q156 378 156 326V255Z"),
        "↑": (600, "M562 398 385 555Q351 585 345 605V0H255V604Q252 595 242 581Q231 567 218 555L38 395V512L299 740L562 513Z"),
        "↓": (600, "M562 332V217L299 -10L38 218V335L218 175Q231 163 242 149Q252 135 255 126V730H345V125Q351 145 385 175Z"),
        "❯": (600, "M315 0H147L282 365L147 730H315L450 363Z"),
    },
    "kerning": {},
}

MONO_BOLD = {
    # character: (advance width, outline)
    "glyphs": {
        "B": (600, "M77 0V730H301Q406 730 468 679Q531 628 531 542Q531 482 496 439Q462 396 407 387V385Q448 380 480 356Q512 331 530 292Q548 254 548 208Q548 145 519 98Q490 51 437 26Q384 0 312 0ZM199 429H299Q348 429 377 456Q406 482 406 528Q406 573 378 600Q349 626 299 626H199ZM199 104H305Q360 104 392 134Q423 163 423 214Q423 265 392 296Q360 328 305 328H199Z"),
        "E": (600, "M88 0V730H526V620H211V430H491V324H211V110H526V0Z"),
        "O": (600, "M300 -10Q195 -10 134 50Q72 110 72 216V514Q72 620 134 680Q195 740 300 740Q405 740 466 680Q528 620 528 515V216Q528 110 466 50Q405 -10 300 -10ZM300 100Q351 100 377 128Q403 155 403 206V524Q403 575 377 602Q351 630 300 630Q249 630 223 602Q197 575 197 524V206Q197 155 223 128Q249 100 300 100Z"),
        "R": (600, "M77 0V730H307Q380 730 434 703Q487 676 517 628Q547 579 547 513Q547 440 511 386Q475 331 414 308L557 0H420L292 290H201V0ZM201 400H307Q360 400 390 429Q420 458 420 509Q420 560 390 590Q359 620 307 620H201Z"),
        "S": (600, "M303 -10Q229 -10 174 16Q118 42 88 90Q57 139 57 206H180Q180 157 214 128Q247 99 303 99Q357 99 388 128Q420 156 420 204Q420 240 400 268Q379 295 341 305L243 330Q164 350 118 405Q72 460 72 536Q72 629 133 684Q194 740 296 740Q365 740 416 715Q468 690 496 644Q524 599 524 538H402Q402 580 373 606Q344 632 296 632Q249 632 222 606Q194 581 194 540Q194 506 214 484Q233 462 268 452L369 427Q450 407 496 347Q543 287 543 204Q543 139 514 91Q484 43 430 16Q376 -10 303 -10Z"),
        "W": (600, "M90 0 14 730H118L164 220Q166 194 168 154Q171 113 171 85Q174 113 178 154Q181 194 184 220L248 730H355L415 220Q418 194 422 154Q427 113 430 85Q431 113 434 154Q436 194 438 220L483 730H586L506 0H368L312 512Q309 541 306 582Q303 624 301 651Q299 624 296 582Q293 541 290 512L229 0Z"),
    },
    "kerning": {},
}

if __name__ == "__main__":
    OUT.write_text(banner(), encoding="utf-8")
    print(f"wrote {OUT}")
