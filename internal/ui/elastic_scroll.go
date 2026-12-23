package ui

import (
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// renderElasticScrollView wraps ui.ScrollView with iOS-style rubberband overscroll
// and spring bounce-back at both the top and bottom edges (zero-rebuild paint-time LivePose).
func renderElasticScrollView(
	state *AppState,
	scrollState *ui.ScrollState,
	onScroll func(ev ui.ScrollEvent, st *ui.ScrollState),
	styleAttrs []s.Attr,
	children func(),
) {
	if scrollState == nil {
		scrollState = ui.NewScrollState()
	}

	springReturn := ui.Animation{Spring: ui.SpringOptions{Duration: 280 * time.Millisecond, Bounce: 0.28}}
	wheelAnim := ui.Animation{Spring: ui.SpringOptions{Duration: 130 * time.Millisecond, Bounce: 0.2}}
	offsetY := ui.NewAnimated(0, springReturn)

	var (
		overAccum    float32 // >0: top overscroll (shift down), <0: bottom overscroll (shift up)
		lastOverTime time.Time
		overGen      int
	)

	rubber := func(accum float32) float32 {
		if accum > 0 {
			return ui.Rubberband(accum*0.9, 0, 0, 96)
		}
		if accum < 0 {
			return -ui.Rubberband((-accum)*0.9, 0, 0, 96)
		}
		return 0
	}
	springBack := func() {
		if overAccum == 0 && offsetY.Peek() == 0 {
			return
		}
		overAccum = 0
		overGen++
		offsetY.Animate(0, springReturn)
	}

	ui.ScrollView().
		TrackScroll(scrollState).
		OnScroll(func(ev ui.ScrollEvent) bool {
			if onScroll != nil {
				onScroll(ev, scrollState)
			}

			switch ev.Phase {
			case ui.ScrollEnded, ui.ScrollCanceled:
				if overAccum != 0 {
					springBack()
				}
				return false
			}

			if ev.Momentum {
				return false
			}

			y := scrollState.Y()
			maxY := scrollState.MaxY()
			atTop := y <= 1
			atBottom := maxY <= 0 || y >= maxY-1

			if ev.DY < 0 && atTop {
				now := time.Now()
				if overAccum < 0 || now.Sub(lastOverTime) > 350*time.Millisecond {
					overAccum = 0
				}
				lastOverTime = now
				overAccum += -ev.DY
			} else if ev.DY > 0 && atBottom {
				now := time.Now()
				if overAccum > 0 || now.Sub(lastOverTime) > 350*time.Millisecond {
					overAccum = 0
				}
				lastOverTime = now
				overAccum -= ev.DY
			} else {
				if overAccum != 0 {
					springBack()
				}
				return false
			}

			target := rubber(overAccum)
			idleDelay := 260 * time.Millisecond
			if ev.Phase == ui.ScrollNoPhase {
				offsetY.Animate(target, wheelAnim)
				idleDelay = 140 * time.Millisecond
			} else {
				offsetY.Jump(target)
			}

			overGen++
			gen := overGen
			time.AfterFunc(idleDelay, func() {
				state.post(func() {
					if gen == overGen && overAccum != 0 {
						springBack()
					}
				})
			})
			return false
		}).
		Style(styleAttrs...).
		Children(func() {
			ui.Column().Style(
				s.Width(s.Fill),
				ui.LivePose(ui.AnimatedPose{Y: offsetY}),
			).Children(children)
		})
}
