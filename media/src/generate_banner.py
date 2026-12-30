#!/usr/bin/env python3
"""Generate media/banner.svg, the README banner.

    python3 media/src/generate_banner.py

Standard library only. The picture is a pixel t-rex in a beret, painting a
terminal on an easel. Everything is drawn on one grid of PIXEL-sized squares;
edit the drawings below to change it.

Type is drawn as outlines, because GitHub shows README images without web
fonts. The outlines at the end of this file are from Inter 4.1, copyright The
Inter Project Authors (https://github.com/rsms/inter), SIL Open Font License
1.1. Only the characters used here are included.
"""

from pathlib import Path

OUT = Path(__file__).resolve().parents[1] / "banner.svg"

NAME = "HexRex"
TAGLINE = "Browse, preview and save themes for Rex"
SCENE = "A pixel-art t-rex with a beret and a curled mustache paints a terminal on an easel."

# Dracula, https://draculatheme.com
BACKGROUND, FOREGROUND = "#282A36", "#F8F8F2"
COMMENT, PURPLE, PINK, GREEN = "#6272A4", "#BD93F9", "#FF79C6", "#50FA7B"
CYAN, ORANGE, RED, YELLOW = "#8BE9FD", "#FFB86C", "#FF5555", "#F1FA8C"
# Three shades of our own: easel wood, its back leg, and the fold of the beret.
WOOD, UMBER, MAROON = "#B9764A", "#7D4F38", "#B93A46"

W, H = 1280, 396
MARGIN = 48
BASELINE = 228  # of the name
TITLE_SIZE = 167
TAGLINE_BASELINE = 284
GROUND = 340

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

EM = 2048


def set_type(font, text, x, y, size, color, tracking=0.0):
    """Set one line of text with its baseline at y. Tracking is in ems."""
    pen, parts = 0, []
    for i, ch in enumerate(text):
        advance, outline = font["glyphs"][ch]
        if outline:
            parts.append(f'<path transform="translate({pen:g} 0)" d="{outline}"/>')
        if i + 1 < len(text):
            pen += advance + font["kerning"].get(text[i:i + 2], 0) + round(tracking * EM)
        else:
            pen += advance
    scale = size / EM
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


def banner():
    art = [
        # The stem of the H starts inside its box; pull it out to the margin.
        set_type(BOLD, NAME, MARGIN - 9, BASELINE, TITLE_SIZE, FOREGROUND, -0.02),
        set_type(MEDIUM, TAGLINE, MARGIN - 2, TAGLINE_BASELINE, 28, FOREGROUND),
        *picture(),
    ]

    body = "\n".join(art)
    return f"""<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 {W} {H}" width="{W}" height="{H}" role="img" aria-labelledby="title desc">
<title id="title">{NAME}</title>
<desc id="desc">{TAGLINE}. {SCENE}</desc>
<rect width="{W}" height="{H}" fill="{BACKGROUND}"/>
{body}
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
        ",": (621, "M125 -371 213 214H450L285 -371Z"),
        "B": (1345, "M165 0V1490H714Q872 1490 976 1438Q1080 1386 1131 1297Q1183 1209 1183 1099Q1183 959 1109 884Q1035 810 931 784V769Q1006 765 1077 721Q1148 678 1194 597Q1241 516 1241 402Q1241 287 1187 196Q1134 105 1022 52Q911 0 738 0ZM393 196H715Q876 196 945 258Q1015 320 1015 413Q1015 518 936 593Q858 669 724 669H393ZM393 845H692Q805 845 882 909Q959 973 959 1080Q959 1172 894 1233Q830 1295 698 1295H393Z"),
        "R": (1327, "M165 0V1490H699Q871 1490 986 1430Q1101 1370 1158 1264Q1215 1159 1215 1022Q1215 872 1147 762Q1079 653 943 602L1271 0H1012L710 563Q704 563 697 563H393V0ZM393 758H675Q839 758 911 827Q984 897 984 1022Q984 1148 911 1221Q838 1295 673 1295H393Z"),
        "a": (1163, "M461 -25Q354 -25 268 14Q183 54 133 130Q83 206 83 316Q83 411 120 472Q157 534 219 569Q281 605 357 623Q434 641 513 650Q661 667 728 679Q795 692 795 751V757Q795 850 740 901Q686 953 581 953Q471 953 408 905Q345 857 322 800L115 854Q153 954 224 1015Q295 1076 386 1104Q478 1132 578 1132Q645 1132 721 1116Q797 1100 864 1058Q931 1017 973 940Q1015 863 1015 742V0H802V153H791Q758 87 677 31Q597 -25 461 -25ZM510 152Q599 152 663 187Q727 223 761 280Q796 337 796 403V546Q780 530 727 518Q675 507 617 499Q559 491 525 487Q432 474 365 436Q299 399 299 313Q299 233 358 192Q418 152 510 152Z"),
        "d": (1266, "M564 -22Q428 -22 322 47Q217 116 156 246Q96 376 96 556Q96 738 157 867Q218 996 323 1064Q429 1132 564 1132Q668 1132 732 1097Q796 1063 831 1016Q867 970 886 936H898V1490H1118V0H904V175H886Q866 139 829 93Q793 47 729 12Q665 -22 564 -22ZM612 165Q752 165 827 274Q902 383 902 558Q902 732 828 838Q754 945 612 945Q515 945 450 894Q386 843 353 755Q321 668 321 558Q321 447 354 358Q387 269 452 217Q517 165 612 165Z"),
        "e": (1203, "M630 -23Q465 -23 345 48Q225 119 160 248Q96 377 96 551Q96 723 159 854Q223 985 339 1058Q455 1132 611 1132Q738 1132 852 1075Q967 1019 1038 895Q1110 772 1110 570V492H317Q323 330 409 244Q495 159 632 159Q724 159 790 199Q857 239 886 317L1093 268Q1053 137 931 57Q809 -23 630 -23ZM318 656H892Q880 788 809 869Q739 950 612 950Q480 950 403 863Q327 777 318 656Z"),
        "f": (777, "M702 1118V939H452V0H232V939H20V1118H232V1246Q232 1350 278 1420Q325 1490 400 1525Q476 1560 565 1560Q631 1560 678 1549Q726 1539 749 1530L698 1352Q682 1356 658 1362Q634 1368 600 1368Q521 1368 486 1329Q452 1290 452 1216V1118Z"),
        "h": (1232, "M368 662V0H148V1490H366V917Q419 1028 504 1080Q589 1132 704 1132Q875 1132 980 1024Q1085 917 1085 710V0H864V683Q864 804 801 872Q738 940 628 940Q516 940 442 867Q368 795 368 662Z"),
        "i": (516, "M148 0V1118H368V0ZM259 1289Q202 1289 161 1327Q121 1365 121 1419Q121 1474 161 1512Q202 1550 259 1550Q316 1550 357 1512Q398 1474 398 1419Q398 1365 357 1327Q316 1289 259 1289Z"),
        "m": (1819, "M148 0V1118H357L362 909Q405 1025 491 1081Q577 1137 677 1137Q786 1137 858 1075Q930 1013 963 902Q1005 1015 1101 1076Q1198 1137 1317 1137Q1416 1137 1496 1094Q1576 1051 1623 966Q1671 881 1671 754V0H1451V732Q1451 844 1388 894Q1326 944 1241 944Q1137 944 1077 880Q1018 816 1018 716V0H801V746Q801 836 743 890Q686 944 597 944Q505 944 436 880Q368 817 368 695V0Z"),
        "n": (1232, "M368 662V0H148V1118H358L359 903Q411 1021 498 1076Q586 1132 704 1132Q875 1132 979 1024Q1084 917 1084 710V0H864V683Q864 804 801 872Q738 940 628 940Q516 940 442 867Q368 795 368 662Z"),
        "o": (1237, "M618 -23Q461 -23 343 49Q226 121 161 250Q96 380 96 553Q96 727 161 857Q226 988 343 1060Q461 1132 618 1132Q776 1132 893 1060Q1011 988 1076 857Q1141 727 1141 553Q1141 380 1076 250Q1011 121 893 49Q776 -23 618 -23ZM618 163Q720 163 786 216Q853 270 885 358Q918 447 918 553Q918 660 885 749Q853 839 786 892Q720 946 618 946Q517 946 451 892Q385 839 352 749Q320 660 320 553Q320 447 352 358Q385 270 451 216Q517 163 618 163Z"),
        "p": (1266, "M148 -418V1118H362V936H380Q399 970 434 1016Q470 1063 534 1097Q598 1132 703 1132Q837 1132 942 1064Q1048 996 1109 867Q1170 738 1170 556Q1170 376 1110 246Q1050 116 944 47Q839 -22 703 -22Q601 -22 537 12Q473 47 436 93Q400 139 380 175H368V-418ZM654 165Q750 165 814 217Q879 269 912 358Q945 447 945 558Q945 668 912 755Q880 843 815 894Q751 945 654 945Q512 945 438 838Q364 732 364 558Q364 383 439 274Q514 165 654 165Z"),
        "r": (792, "M148 0V1118H361V938H373Q403 1029 480 1081Q558 1134 656 1134Q677 1134 704 1132Q732 1130 749 1128V918Q737 921 703 925Q669 930 634 930Q519 930 443 859Q368 789 368 679V0Z"),
        "s": (1103, "M549 -23Q367 -23 247 55Q128 134 98 283L305 326Q350 155 551 155Q658 155 720 199Q783 244 783 306Q783 412 626 447L438 490Q130 559 130 799Q130 899 185 974Q241 1049 338 1090Q436 1132 563 1132Q744 1132 847 1054Q950 977 986 853L789 810Q768 869 716 913Q664 958 565 958Q474 958 413 917Q352 876 352 813Q352 757 392 722Q433 688 525 667L705 627Q1010 558 1010 325Q1010 223 951 144Q893 66 789 21Q685 -23 549 -23Z"),
        "t": (697, "M626 1118V939H403V302Q403 235 431 203Q460 172 525 172Q543 172 570 176Q598 180 618 184L657 8Q622 -4 581 -9Q541 -15 503 -15Q351 -15 267 63Q183 142 183 284V939H20V1118H183V1384H403V1118Z"),
        "v": (1177, "M468 0 46 1118H284L505 483Q531 409 551 335Q571 262 590 188Q608 261 628 335Q648 409 673 483L894 1118H1130L708 0Z"),
        "w": (1698, "M393 0 57 1118H289L412 655Q435 565 461 457Q488 350 514 219Q540 345 566 453Q592 561 617 655L740 1118H960L1082 655Q1105 564 1131 456Q1157 349 1183 221Q1208 348 1234 455Q1260 562 1284 655L1407 1118H1641L1304 0H1083L945 481Q920 569 896 667Q872 766 849 867Q825 766 801 666Q777 567 752 481L614 0Z"),
        "x": (1141, "M57 0 439 574 80 1118H328L454 915Q490 856 519 801Q548 747 575 696Q602 747 629 801Q657 856 694 915L823 1118H1067L703 566L1084 0H837L687 238Q652 294 623 346Q595 398 568 448Q543 398 516 346Q489 294 454 238L302 0Z"),
    },
    "kerning": {
        "Re": -28,
        "av": -32,
        "ev": -39,
        "ew": -34,
        "ex": -44,
        "fo": -55,
        "ow": -34,
        "re": -39,
        "ro": -39,
        "th": 2,
        "ve": -39,
    },
}

if __name__ == "__main__":
    OUT.write_text(banner(), encoding="utf-8")
    print(f"wrote {OUT}")
