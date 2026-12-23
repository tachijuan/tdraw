package connector

import "testing"

func TestScratchDump(t *testing.T) {
	dump := func(name string, path []Pt) {
		t.Logf("%s: %v", name, path)
	}
	dump("straight-h", Route(Pt{0, 0}, Pt{10, 0}, nil, RouteOrthogonal))
	dump("straight-v", Route(Pt{0, 0}, Pt{0, 10}, nil, RouteOrthogonal))
	dump("wall", Route(Pt{0, 0}, Pt{10, 0}, []Rect{{X: 4, Y: -2, W: 2, H: 6}}, RouteOrthogonal))
	dump("L", RouteDirs(Pt{0, 0}, Pt{10, 5}, DirRight, DirUp, nil, RouteOrthogonal))
	dump("facing", RouteDirs(Pt{0, 2}, Pt{10, 2}, DirRight, DirLeft, nil, RouteOrthogonal))
	dump("box-around", RouteDirs(Pt{0, 0}, Pt{6, 0}, DirRight, DirLeft, []Rect{
		{X: 2, Y: -1, W: 2, H: 4}, {X: 2, Y: -1, W: 2, H: 4},
	}, RouteOrthogonal))
	dump("stair", Route(Pt{0, 0}, Pt{6, 4}, nil, RouteStaircase))
	dump("stair-wall", Route(Pt{0, 0}, Pt{8, 4}, []Rect{{X: 3, Y: 1, W: 2, H: 2}}, RouteStaircase))
	dump("adjacent", RouteDirs(Pt{0, 0}, Pt{1, 0}, DirRight, DirLeft, nil, RouteOrthogonal))
	dump("same", Route(Pt{3, 3}, Pt{3, 3}, nil, RouteOrthogonal))
	dump("stair-same", Route(Pt{3, 3}, Pt{3, 3}, nil, RouteStaircase))
	dump("blocked-all", RouteDirs(Pt{5, 5}, Pt{9, 5}, DirRight, DirLeft, []Rect{
		{X: 0, Y: 0, W: 20, H: 20},
	}, RouteOrthogonal))
}