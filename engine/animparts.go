package engine

import "fmt"

// animParts are the library's animated parts drawn at the current scale:
// one cell each, 4×4×4 sub-voxels per frame. They come after everything
// else in the default palette, so adding them shifts no index.
var animParts = []string{`
name: candle
tags: animated
fps: 6
legend: c=cream f=flame t=flame-tip
layer 0
....
.cc.
.cc.
....
layer 1
....
.cc.
.cc.
....
layer 2
....
.ff.
.ff.
....
layer 3
....
.t..
....
....
frame 1
layer 0
....
.cc.
.cc.
....
layer 1
....
.cc.
.cc.
....
layer 2
....
.ft.
.ff.
....
layer 3
....
..t.
....
....
frame 2
layer 0
....
.cc.
.cc.
....
layer 1
....
.cc.
.cc.
....
layer 2
....
.ff.
.tf.
....
layer 3
....
....
.t..
....
`, `
name: lantern-flicker
tags: animated
fps: 5
legend: m=metal f=flame t=flame-tip
layer 0
.mm.
mmmm
mmmm
.mm.
layer 1
m..m
.ff.
.ff.
m..m
layer 2
m..m
.tt.
.tt.
m..m
layer 3
.mm.
mmmm
mmmm
.mm.
frame 1
layer 0
.mm.
mmmm
mmmm
.mm.
layer 1
m..m
.ff.
.ft.
m..m
layer 2
m..m
.tf.
..t.
m..m
layer 3
.mm.
mmmm
mmmm
.mm.
frame 2
layer 0
.mm.
mmmm
mmmm
.mm.
layer 1
m..m
.tf.
.ff.
m..m
layer 2
m..m
.ft.
.t..
m..m
layer 3
.mm.
mmmm
mmmm
.mm.
`, `
name: traffic-light
tags: animated
turn: yes
fps: 0.5
legend: m=metal k=black n=navy g=neon-cyan y=lamp r=neon-pink
layer 0
....
.mm.
....
....
layer 1
....
.kk.
.gg.
....
layer 2
....
.kk.
.nn.
....
layer 3
....
.kk.
.nn.
....
frame 1
layer 0
....
.mm.
....
....
layer 1
....
.kk.
.nn.
....
layer 2
....
.kk.
.yy.
....
layer 3
....
.kk.
.nn.
....
frame 2
layer 0
....
.mm.
....
....
layer 1
....
.kk.
.nn.
....
layer 2
....
.kk.
.nn.
....
layer 3
....
.kk.
.rr.
....
`, `
name: ceiling-fan
tags: animated
fps: 8
legend: m=metal d=darkwood b=bulb
layer 1
....
.bb.
.bb.
....
layer 2
d..d
.mm.
.mm.
d..d
layer 3
....
.mm.
.mm.
....
frame 1
layer 1
....
.bb.
.bb.
....
layer 2
.d..
.mmd
dmm.
..d.
layer 3
....
.mm.
.mm.
....
frame 2
layer 1
....
.bb.
.bb.
....
layer 2
..d.
dmm.
.mmd
.d..
layer 3
....
.mm.
.mm.
....
`, `
name: pinwheel
tags: animated
fps: 8
legend: r=red y=yellow w=white d=darkwood
layer 0
....
.d..
y..r
....
layer 1
....
....
.ww.
....
layer 2
....
....
.ww.
....
layer 3
....
....
r..y
....
frame 1
layer 0
....
.d..
..r.
....
layer 1
....
....
yww.
....
layer 2
....
....
.wwy
....
layer 3
....
....
.r..
....
frame 2
layer 0
....
.d..
.r..
....
layer 1
....
....
.wwy
....
layer 2
....
....
yww.
....
layer 3
....
....
..r.
....
`, `
name: clock
tags: animated
turn: yes
fps: 1
legend: d=darkwood c=cream k=black r=red
layer 0
....
dddd
dccd
....
layer 1
....
dddd
ckkc
....
layer 2
....
dddd
ckkc
....
layer 3
....
dddd
drrd
....
frame 1
layer 0
....
dddd
dccd
....
layer 1
....
dddd
ckkr
....
layer 2
....
dddd
ckkr
....
layer 3
....
dddd
dccd
....
frame 2
layer 0
....
dddd
drrd
....
layer 1
....
dddd
ckkc
....
layer 2
....
dddd
ckkc
....
layer 3
....
dddd
dccd
....
frame 3
layer 0
....
dddd
dccd
....
layer 1
....
dddd
rkkc
....
layer 2
....
dddd
rkkc
....
layer 3
....
dddd
dccd
....
`, `
name: cauldron
tags: animated
fps: 4
legend: k=black f=flame t=flame-tip p=plant m=mint
layer 0
k..k
.ff.
.ff.
k..k
layer 1
.kk.
kkkk
kkkk
.kk.
layer 2
.kk.
kppk
kppk
.kk.
layer 3
....
.m..
....
....
frame 1
layer 0
k..k
.ft.
.ff.
k..k
layer 1
.kk.
kkkk
kkkk
.kk.
layer 2
.kk.
kpmk
kppk
.kk.
layer 3
....
....
..m.
....
frame 2
layer 0
k..k
.ff.
.tf.
k..k
layer 1
.kk.
kkkk
kkkk
.kk.
layer 2
.kk.
kppk
kmpk
.kk.
layer 3
....
..m.
....
....
frame 3
layer 0
k..k
.tf.
.ff.
k..k
layer 1
.kk.
kkkk
kkkk
.kk.
layer 2
.kk.
kppk
kppk
.kk.
layer 3
....
....
.m..
....
`, `
name: aquarium
tags: animated
turn: yes
fps: 4
legend: d=darkwood w=water p=plant r=red y=yellow
layer 0
dddd
dddd
dddd
dddd
layer 1
pwww
wwww
wwww
wwww
layer 2
pwww
wwww
wwww
rwww
layer 3
wwww
wwww
wwww
wwww
frame 1
layer 0
dddd
dddd
dddd
dddd
layer 1
pwww
wwww
wwww
wwww
layer 2
pwww
wwww
wwww
yrww
layer 3
wwww
wwww
wwww
wwww
frame 2
layer 0
dddd
dddd
dddd
dddd
layer 1
pwww
wwww
wwww
wwww
layer 2
pwww
wwww
wwww
wyrw
layer 3
wwww
wwww
wwww
wwww
frame 3
layer 0
dddd
dddd
dddd
dddd
layer 1
pwww
wwww
wwww
wwww
layer 2
pwww
wwww
wwww
wwyr
layer 3
wwww
wwww
wwww
wwww
frame 4
layer 0
dddd
dddd
dddd
dddd
layer 1
pwww
wwww
wwww
wwww
layer 2
pwww
wwww
wwww
wwwy
layer 3
wwww
wwww
wwww
wwww
frame 5
layer 0
dddd
dddd
dddd
dddd
layer 1
pwww
wwww
wwww
wwww
layer 2
pwww
wwww
wwww
wwww
layer 3
wwww
wwww
wwww
wwww
`, `
name: warning-beacon
tags: animated
fps: 8
legend: m=metal l=lamp y=yellow
layer 0
....
.mm.
.mm.
....
layer 1
....
.ly.
.yy.
....
layer 2
....
.ly.
.yy.
....
layer 3
....
.mm.
.mm.
....
frame 1
layer 0
....
.mm.
.mm.
....
layer 1
....
.yl.
.yy.
....
layer 2
....
.yl.
.yy.
....
layer 3
....
.mm.
.mm.
....
frame 2
layer 0
....
.mm.
.mm.
....
layer 1
....
.yy.
.yl.
....
layer 2
....
.yy.
.yl.
....
layer 3
....
.mm.
.mm.
....
frame 3
layer 0
....
.mm.
.mm.
....
layer 1
....
.yy.
.ly.
....
layer 2
....
.yy.
.ly.
....
layer 3
....
.mm.
.mm.
....
`, `
name: firefly-bush
tags: animated
fps: 3
legend: l=leaves g=lit-window
layer 0
.ll.
llll
llll
.ll.
layer 1
.ll.
llll
llll
.ll.
layer 2
g...
.ll.
.ll.
...g
frame 1
layer 0
.ll.
llll
llll
.ll.
layer 1
.ll.
llll
llll
.lg.
layer 2
....
.ll.
.ll.
....
layer 3
.g..
....
....
....
frame 2
layer 0
.ll.
llll
llll
.ll.
layer 1
.ll.
llll
lllg
.ll.
layer 2
...g
.ll.
.ll.
....
layer 3
....
....
....
....
frame 3
layer 0
.ll.
llll
llll
.ll.
layer 1
.ll.
gll.
llll
.ll.
layer 2
....
.ll.
.ll.
g...
layer 3
....
...g
....
....
`, `
name: arrow-sign
tags: animated
turn: yes
fps: 4
legend: m=metal k=black a=neon-cyan
layer 0
....
....
m..m
....
layer 1
....
....
akkk
....
layer 2
....
....
kakk
....
layer 3
....
....
akkk
....
frame 1
layer 0
....
....
m..m
....
layer 1
....
....
kakk
....
layer 2
....
....
kkak
....
layer 3
....
....
kakk
....
frame 2
layer 0
....
....
m..m
....
layer 1
....
....
kkak
....
layer 2
....
....
kkka
....
layer 3
....
....
kkak
....
`, `
name: water-drip
tags: animated
fps: 6
legend: w=water g=glass
layer 0
wwww
wwww
wwww
wwww
layer 3
....
.g..
....
....
frame 1
layer 0
wwww
wwww
wwww
wwww
layer 2
....
.g..
....
....
frame 2
layer 0
wwww
wwww
wwww
wwww
layer 1
....
.g..
....
....
frame 3
layer 0
wwww
wggw
wggw
wwww
layer 1
....
.g..
....
....
frame 4
layer 0
gggg
gwwg
gwwg
gggg
frame 5
layer 0
wwww
wwww
wwww
wwww
`, `
name: chimney-smoke
tags: animated
fps: 3
legend: b=brick w=white c=concrete
layer 0
....
.bb.
.bb.
....
layer 1
....
.bb.
.bb.
....
layer 2
....
.w..
....
....
frame 1
layer 0
....
.bb.
.bb.
....
layer 1
....
.bb.
.bb.
....
layer 2
....
.ww.
....
....
frame 2
layer 0
....
.bb.
.bb.
....
layer 1
....
.bb.
.bb.
....
layer 3
..w.
..w.
....
....
frame 3
layer 0
....
.bb.
.bb.
....
layer 1
....
.bb.
.bb.
....
layer 3
...c
....
....
....
`}

// withAnimParts appends the animated parts to pal (materials named as in
// the default palette) and returns it.
func withAnimParts(pal []BlockType) []BlockType {
	w := &World{Palette: pal}
	for _, text := range animParts {
		d, err := ParsePart(w.Palette, text)
		if err != nil {
			panic(fmt.Sprintf("animated part: %v", err))
		}
		if w.Named(d.Name) != 0 {
			panic("animated part " + d.Name + " is already in the palette")
		}
		if err := w.AddPart(d); err != nil {
			panic(err)
		}
	}
	return w.Palette
}
