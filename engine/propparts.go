package engine

import "fmt"

// propParts are the library's static furniture and small props drawn at
// the current scale: one cell each, 4×4×4 sub-voxels. They come after the
// animated parts in the default palette, so adding them shifts no index.
// Parts that face a way have their front to the south (row 3) and turn.
var propParts = []string{
	// furniture
	`
name: armchair
tags: furniture
turn: yes
legend: f=fabric d=darkwood
layer 0
d..d
....
....
d..d
layer 1
ffff
ffff
ffff
ffff
layer 2
ffff
f..f
f..f
f..f
layer 3
ffff
....
....
....
`, `
name: small-chair
tags: furniture
turn: yes
legend: l=lightwood d=darkwood
layer 0
d..d
....
....
d..d
layer 1
llll
llll
llll
llll
layer 2
d..d
....
....
....
layer 3
dddd
....
....
....
`, `
name: round-stool
tags: furniture
legend: d=darkwood r=red
layer 0
....
.dd.
.dd.
....
layer 1
....
.dd.
.dd.
....
layer 2
.rr.
rrrr
rrrr
.rr.
`, `
name: side-table
tags: furniture
legend: d=darkwood l=lightwood g=glass p=plant
layer 0
d..d
....
....
d..d
layer 1
d..d
....
....
d..d
layer 2
llll
llll
llll
llll
layer 3
....
.g..
....
....
`, `
name: round-table
tags: furniture
legend: d=darkwood l=lightwood
layer 0
....
.dd.
.dd.
....
layer 1
....
.dd.
.dd.
....
layer 2
.ll.
llll
llll
.ll.
`, `
name: single-bed
tags: furniture
turn: yes
legend: d=darkwood w=paper b=rug
layer 0
dddd
dddd
dddd
dddd
layer 1
dddd
wwww
bbbb
bbbb
layer 2
dddd
....
....
....
layer 3
dddd
....
....
....
`, `
name: wardrobe
tags: furniture
turn: yes
legend: d=darkwood l=lightwood
layer 0
dddd
dddd
dddd
dddd
layer 1
dddd
dddd
dddd
lddl
layer 2
dddd
dddd
dddd
lddl
layer 3
dddd
dddd
dddd
dddd
`, `
name: drawer-chest
tags: furniture
turn: yes
legend: d=darkwood l=lightwood m=metal t=terracotta p=plant
layer 0
dddd
dddd
dddd
lmml
layer 1
dddd
dddd
dddd
dddd
layer 2
dddd
dddd
dddd
lmml
layer 3
....
.p..
.t..
....
`, `
name: bookcase
tags: furniture
turn: yes
legend: d=darkwood r=red n=navy y=yellow t=teal m=mint
layer 0
dddd
dddd
dddd
dntd
layer 1
dddd
dddd
dddd
dddd
layer 2
dddd
dddd
dddd
dryd
layer 3
dddd
dddd
dddd
dddd
`, `
name: beanbag
tags: furniture
legend: v=lavender
layer 0
.vv.
vvvv
vvvv
.vv.
layer 1
.vv.
vvvv
vvvv
.vv.
layer 2
.vv.
vvvv
....
....
`,
	// office
	`
name: writing-desk
tags: office
turn: yes
legend: l=lightwood d=darkwood m=metal r=red
layer 0
l..d
...d
...d
l..d
layer 1
l..d
...d
...d
l..m
layer 2
llll
llll
llll
llll
layer 3
....
.rr.
....
....
`, `
name: monitor
tags: office
turn: yes
legend: k=black s=screen-blue
layer 0
....
.kk.
.kk.
....
layer 1
....
.kk.
....
....
layer 2
....
kkkk
ssss
....
layer 3
....
kkkk
ssss
....
`, `
name: laptop
tags: office
turn: yes
legend: m=metal k=black s=screen-blue
layer 0
mmmm
mmmm
mkkm
mmmm
layer 1
ssss
....
....
....
layer 2
ssss
....
....
....
`, `
name: office-chair
tags: office
turn: yes
legend: k=black m=metal n=navy
layer 0
k..k
.mm.
.mm.
k..k
layer 1
nnnn
nnnn
nnnn
nnnn
layer 2
.mm.
....
....
....
layer 3
nnnn
....
....
....
`, `
name: filing-cabinet
tags: office
turn: yes
legend: a=mint m=metal
layer 0
aaaa
aaaa
aaaa
aaaa
layer 1
aaaa
aaaa
aaaa
amma
layer 2
aaaa
aaaa
aaaa
aaaa
layer 3
aaaa
aaaa
aaaa
amma
`, `
name: globe
tags: office
legend: d=darkwood w=water p=plant
layer 0
....
.dd.
.dd.
....
layer 1
.ww.
wpww
wwpp
.ww.
layer 2
.pw.
ppww
wwwp
.wp.
layer 3
....
.ww.
.pw.
....
`, `
name: book-stack
tags: office
legend: r=red n=navy y=yellow p=paper
layer 0
....
rrrp
rrrp
....
layer 1
....
.nnn
.nnn
....
layer 2
....
pyy.
pyy.
....
`,
	// kitchen
	`
name: mini-fridge
tags: kitchen
turn: yes
legend: a=mint m=metal
layer 0
aaaa
aaaa
aaaa
aaaa
layer 1
aaaa
aaaa
aaaa
aaam
layer 2
aaaa
aaaa
aaaa
aaam
layer 3
aaaa
aaaa
aaaa
aaaa
`, `
name: stove
tags: kitchen
turn: yes
legend: w=white k=black m=metal
layer 0
wwww
wwww
wwww
wwww
layer 1
wwww
wwww
wwww
wkkw
layer 2
kkkk
kkkk
kkkk
wwww
layer 3
....
.mm.
.mm.
....
`, `
name: kitchen-sink
tags: kitchen
turn: yes
legend: l=lightwood m=metal k=black
layer 0
llll
llll
llll
llll
layer 1
llll
lmml
lmml
lkkl
layer 2
mmmm
m..m
m..m
mmmm
layer 3
.m..
.m..
....
....
`, `
name: microwave
tags: kitchen
turn: yes
legend: w=white k=black s=screen-blue
layer 0
....
wwww
wwww
kkkw
layer 1
....
wwww
wwww
kkks
`, `
name: kettle
tags: kitchen
turn: yes
legend: r=red k=black
layer 0
....
rrr.
rrr.
rrr.
layer 1
....
rrr.
rrrr
rrr.
layer 2
....
.k..
...r
.k..
layer 3
....
.k..
.k..
.k..
`, `
name: mug
tags: kitchen
turn: yes
legend: r=red d=darkwood
layer 0
....
rrr.
rrrr
rrr.
layer 1
....
rrr.
rdrr
rrr.
`,
	// food
	`
name: fruit-bowl
tags: food
legend: w=white r=red y=yellow p=plant
layer 0
....
.ww.
.ww.
....
layer 1
.ww.
wryw
wpyw
.ww.
layer 2
....
.r..
..p.
....
`, `
name: cake
tags: food
legend: l=lightwood f=fabric w=white r=red t=flame-tip
layer 0
.ll.
llll
llll
.ll.
layer 1
.ff.
ffff
ffff
.ff.
layer 2
.ww.
wrww
wwwr
.ww.
layer 3
....
..t.
....
....
`, `
name: bread-board
tags: food
turn: yes
legend: d=darkwood t=terracotta c=cream
layer 0
....
dddd
dddd
dddd
layer 1
....
tttc
tttc
....
layer 2
....
.ttc
.ttc
....
`, `
name: pizza
tags: food
legend: t=terracotta y=yellow r=red p=plant
layer 0
.tt.
tyrt
tpyt
.tt.
`, `
name: onigiri
tags: food
turn: yes
legend: w=white k=black
layer 0
....
wwww
wkkw
....
layer 1
....
.ww.
.ww.
....
`, `
name: ice-cream
tags: food
legend: l=lightwood f=fabric r=red
layer 0
....
.ll.
.ll.
....
layer 1
....
.ll.
.ll.
....
layer 2
.ff.
ffff
ffff
.ff.
layer 3
....
.fr.
.ff.
....
`,
	// bath
	`
name: toilet
tags: bath
turn: yes
legend: w=white b=water m=metal
layer 0
....
.ww.
.ww.
....
layer 1
wwww
wwww
wbbw
.ww.
layer 2
wwww
....
....
....
layer 3
wmww
....
....
....
`, `
name: bathtub
tags: bath
turn: yes
legend: w=white b=water m=metal y=yellow
layer 0
wwww
wwww
wwww
wwww
layer 1
wwww
wwww
wwww
wwww
layer 2
wwww
wbbw
wbbw
wwww
layer 3
.m..
....
.y..
....
`, `
name: washbasin
tags: bath
turn: yes
legend: w=white b=water m=metal
layer 0
....
.ww.
.ww.
....
layer 1
....
.ww.
.ww.
....
layer 2
....
wwww
wbbw
wwww
layer 3
.m..
.m..
....
....
`, `
name: washing-machine
tags: bath
turn: yes
legend: w=white g=glass k=black
layer 0
wwww
wwww
wwww
wwww
layer 1
wwww
wwww
wwww
wggw
layer 2
wwww
wwww
wwww
wggw
layer 3
wwww
wwww
wwww
wwkw
`, `
name: towel-rack
tags: bath
turn: yes
legend: m=metal f=fabric t=teal
layer 0
m..m
....
....
....
layer 1
mf.m
....
....
....
layer 2
mftm
....
....
....
layer 3
mftm
....
....
....
`, `
name: mirror
tags: bath
turn: yes
legend: d=darkwood g=glass
layer 0
dddd
d..d
....
....
layer 1
dggd
....
....
....
layer 2
dggd
....
....
....
layer 3
dddd
....
....
....
`, `
name: laundry-basket
tags: bath
legend: l=lightwood f=fabric n=navy t=teal
layer 0
.ll.
llll
llll
.ll.
layer 1
.ll.
lfnl
ltfl
.ll.
layer 2
....
.f..
..n.
....
`,
	// decor
	`
name: table-lamp
tags: decor
legend: d=darkwood c=cream b=bulb
layer 0
....
.dd.
.dd.
....
layer 1
....
.bb.
.bb.
....
layer 2
.cc.
cccc
cccc
.cc.
layer 3
....
.cc.
.cc.
....
`, `
name: standing-lamp
tags: decor
legend: m=metal c=cream b=bulb
layer 0
....
.mm.
.mm.
....
layer 1
....
.m..
....
....
layer 2
....
.bb.
.bb.
....
layer 3
.cc.
cccc
cccc
.cc.
`, `
name: cactus
tags: decor
legend: t=terracotta p=plant f=pink
layer 0
.tt.
tttt
tttt
.tt.
layer 1
....
.pp.
.pp.
....
layer 2
....
.ppp
ppp.
....
layer 3
....
.pf.
.pp.
....
`, `
name: houseplant
tags: decor
legend: t=terracotta p=plant
layer 0
....
.tt.
.tt.
....
layer 1
....
.tt.
.tt.
....
layer 2
.p.p
pppp
pppp
p.p.
layer 3
p..p
.p..
..p.
p..p
`, `
name: flower-vase
tags: decor
legend: v=lavender p=plant f=fabric y=yellow r=red
layer 0
....
.vv.
.vv.
....
layer 1
....
.vv.
.vv.
....
layer 2
....
.p..
..p.
....
layer 3
....
.fy.
.rf.
....
`, `
name: easel
tags: decor
turn: yes
legend: d=darkwood a=mint t=teal f=fabric y=yellow
layer 0
.d..
d..d
....
....
layer 1
....
dddd
....
....
layer 2
....
atfy
....
....
layer 3
....
ftya
....
....
`, `
name: gift-box
tags: decor
legend: r=red y=yellow
layer 0
....
ryr.
yyy.
ryr.
layer 1
....
ryr.
yyy.
ryr.
layer 2
....
y.y.
.y..
....
`, `
name: fishbowl
tags: decor
legend: g=glass b=water t=terracotta
layer 0
.gg.
gbbg
gbbg
.gg.
layer 1
.gg.
gtbg
gbbg
.gg.
`, `
name: round-rug
tags: decor
legend: r=rug c=cream
layer 0
.rr.
rccr
rccr
.rr.
`, `
name: wall-shelf
tags: decor
turn: yes
legend: d=darkwood r=red n=navy p=plant t=terracotta
layer 1
d..d
....
....
....
layer 2
dddd
dddd
....
....
layer 3
rn.t
...p
....
....
`,
	// garden
	`
name: stump
tags: garden
legend: o=log r=red c=cream
layer 0
.oo.
oooo
oooo
.oo.
layer 1
.oo.
oooo
oooo
.oo.
layer 2
....
....
..r.
....
`, `
name: toadstool
tags: garden
legend: c=cream r=red w=white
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
.rr.
rwrr
rrrw
.rr.
layer 3
....
.rw.
.rr.
....
`, `
name: mossy-rock
tags: garden
legend: s=stone p=plant
layer 0
.ss.
ssss
ssss
.ss.
layer 1
....
.sss
sss.
....
layer 2
....
.pp.
....
....
`, `
name: tulip-planter
tags: garden
legend: w=darkwood s=dirt p=plant r=red f=pink y=yellow
layer 0
wwww
wssw
wssw
wwww
layer 1
wwww
wppw
wppw
wwww
layer 2
....
.rf.
.yr.
....
`, `
name: garden-gnome
tags: garden
turn: yes
legend: n=navy w=white c=cream r=red
layer 0
....
.nn.
.nn.
....
layer 1
....
.nn.
.ww.
....
layer 2
....
.rr.
.cc.
....
layer 3
....
.r..
....
....
`, `
name: birdhouse
tags: garden
turn: yes
legend: d=darkwood l=lightwood k=black r=roof-red
layer 0
....
.d..
....
....
layer 1
....
.ll.
.ll.
....
layer 2
....
.ll.
.kl.
....
layer 3
.rr.
.rr.
.rr.
.rr.
`, `
name: pumpkin
tags: garden
legend: o=terracotta p=plant
layer 0
.oo.
oooo
oooo
.oo.
layer 1
.oo.
oooo
oooo
.oo.
layer 2
....
.p..
....
....
`, `
name: sprouts
tags: garden
legend: s=dirt p=plant
layer 0
ssss
ssss
ssss
ssss
layer 1
p..p
..p.
p...
..p.
`, `
name: pup-tent
tags: garden
turn: yes
legend: a=yellow r=red k=black
layer 0
aaaa
aaaa
aaaa
akka
layer 1
.rr.
.rr.
.rr.
.rr.
`,
	// street
	`
name: trash-bin
tags: street
legend: g=metal k=black
layer 0
.gg.
gggg
gggg
.gg.
layer 1
.gg.
gggg
gggg
.gg.
layer 2
.gg.
gggg
gggg
.gg.
layer 3
....
.kk.
.kk.
....
`, `
name: bollard
tags: street
legend: k=black y=yellow
layer 0
....
.kk.
.kk.
....
layer 1
....
.yy.
.yy.
....
layer 2
....
.kk.
.kk.
....
`, `
name: signpost
tags: street
turn: yes
legend: d=darkwood l=lightwood
layer 0
....
.d..
....
....
layer 1
....
.d..
....
....
layer 2
....
llll
....
....
layer 3
....
lll.
....
....
`, `
name: beach-parasol
tags: street
legend: m=metal r=red w=white
layer 0
....
.mm.
.mm.
....
layer 1
....
.m..
....
....
layer 2
....
.m..
....
....
layer 3
.rw.
rwrw
wrwr
.wr.
`, `
name: phone-booth
tags: street
turn: yes
legend: r=red g=glass k=black b=bulb
layer 0
rrrr
rrrr
rrrr
rrrr
layer 1
rrrr
g..g
g..g
rggr
layer 2
rkrr
g..g
g..g
rggr
layer 3
rrrr
rrrr
rrrr
rbbr
`, `
name: stop-sign
tags: street
turn: yes
legend: m=metal r=red w=white
layer 0
....
....
.m..
....
layer 1
....
....
.rr.
....
layer 2
....
....
rwwr
....
layer 3
....
....
.rr.
....
`, `
name: postbox
tags: street
turn: yes
legend: r=red k=black
layer 0
.rr.
rrrr
rrrr
.rr.
layer 1
.rr.
rrrr
rrrr
.rr.
layer 2
.rr.
rrrr
rrrr
.kk.
layer 3
....
.rr.
.rr.
....
`, `
name: cardboard-box
tags: street
legend: l=lightwood c=cream
layer 0
....
lll.
lll.
lll.
layer 1
....
lcl.
lcl.
lcl.
`, `
name: sack
tags: street
legend: s=sand d=darkwood
layer 0
.ss.
ssss
ssss
.ss.
layer 1
....
.ss.
.ss.
....
layer 2
....
.d..
....
....
`,
}

// withPropParts returns pal with the static props appended.
func withPropParts(pal []BlockType) []BlockType {
	w := &World{Palette: pal}
	for _, text := range propParts {
		d, err := ParsePart(w.Palette, text)
		if err != nil {
			panic(fmt.Sprintf("prop part: %v", err))
		}
		if w.Named(d.Name) != 0 || w.Named(d.Name+".0") != 0 {
			panic("prop part " + d.Name + " is already in the palette")
		}
		if err := w.AddPart(d); err != nil {
			panic(err)
		}
	}
	return w.Palette
}
