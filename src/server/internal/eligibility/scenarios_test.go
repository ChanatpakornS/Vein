package eligibility_test

// ac24Units is the AC-24 reference tree: Hospital → Surgery Department → Ward
// 5A, Ward 5B → Step-down Team, and Hospital → Medicine Department → Ward 3A.
// Surgery and Medicine are trading boundaries.
var ac24Units = []struct {
	key, parent, name string
	boundary          bool
}{
	{"surgery", "hospital", "Surgery Department", true},
	{"ward-5a", "surgery", "Ward 5A", false},
	{"ward-5b", "surgery", "Ward 5B", false},
	{"step-down", "ward-5b", "Step-down Team", false},
	{"medicine", "hospital", "Medicine Department", true},
	{"ward-3a", "medicine", "Ward 3A", false},
}

// ac24Homes maps each AC-24 person to their home unit. All three are RNs in
// the Nursing track.
var ac24Homes = map[string]string{
	"Ann": "ward-5a",
	"Cat": "ward-5b",
	"Dee": "surgery",
}

// ac24Cases are the AC-24 expected results, for an RN-minimum Nursing shift.
var ac24Cases = []struct {
	person, shiftUnit string
	allowed           bool
}{
	{"Ann", "ward-5a", true},
	{"Cat", "ward-5a", true},
	{"Dee", "ward-5a", true},
	{"Dee", "step-down", true},
	{"Ann", "step-down", true},
	{"Ann", "surgery", false},
	{"Cat", "ward-3a", false},
	{"Dee", "ward-3a", false},
}
