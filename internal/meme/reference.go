// Package meme shares the production choices between the writer, review UI
// and local renderer. Names are editorial references. Only original staging
// instructions travel to the video provider.
package meme

type Reference struct {
	ID, Name, Fit, Direction string
}

var catalog = []Reference{
	{"observed", "Everyday observation", "An ordinary, recognisable moment that speaks for itself.",
		"Natural light in one lived-in setting. Stay with the ordinary task from a bystander's eye level. Let the people carry on unselfconsciously."},
	{"office", "Office documentary", "Red tape, pointless work and workplace absurdity.",
		"Workplace mockumentary style. In a cramped open-plan office with blinds and fluorescent light, a colleague quietly gets on with work. Observe from across the desk."},
	{"buttons", "Two Buttons", "Two mutually painful choices.",
		"On a worn workshop console, an anxious operator hovers between two equally tempting physical buttons. Show the choice backfiring on the console itself."},
	{"distracted", "Distracted Boyfriend", "Abandoning a commitment for a flashy distraction.",
		"On a busy pedestrian street, a pair of colleagues walk together. One turns toward an alluring distraction as their partner notices. Candid wide framing holds all three roles and the betrayed side-eye."},
	{"fine", "This Is Fine", "Calm denial while problems accumulate.",
		"At a small cafe table, a composed adult takes one measured sip while an ordinary, harmless mess visibly spreads around them. A slow pullback reveals the full scale of the problem. Keep the oblivious smile."},
	{"meeting", "Boardroom Suggestion", "The simple fix nobody in charge wants to hear.",
		"In a stuffy conference room a practical teammate tries to finish up. Eager management immediately undoes the fix. Keep the table in view."},
	{"same", "Pointing at Each Other · Mutual blame", "Identical solutions, circular ownership or shifting blame.",
		"In a loading bay, two ordinary couriers in plain matching work coats each discover the other has the exact same problem. They point at each other in perfect symmetry. Hold a candid wide two-shot. No costumes."},
	{"butterfly", "Is This a Pigeon?", "A confident misdiagnosis or absurd classification.",
		"In a daylight courtyard, an overconfident guide gestures at a conspicuously wrong object as if making a brilliant identification. The visitor follows the advice literally."},
	{"dominoes", "Domino Effect", "A tiny choice that triggers disproportionate consequences.",
		"In a real workshop, an adult nudges the smallest item in a row of progressively larger, lightweight objects. A low tracking shot follows the chain reaction toward the one thing they meant to protect."},
	{"waiting", "Waiting Skeleton · Still waiting", "A promised quick result that takes forever.",
		"In a drab waiting room, match cuts keep one very human, very patient adult in the same plastic chair as daylight fades and empty cups accumulate. Let the delay change the purpose of the visit."},
	{"handshake", "Epic Handshake", "Unlikely allies united by one surprising thing.",
		"At the edge of a busy worksite two adults from visibly different trades notice the same problem. An emphatic handshake locks them into a ridiculous shared consequence."},
	{"success", "Task Failed Successfully", "Meeting the metric while defeating the purpose.",
		"In the post's everyday setting, a person achieves a tiny target. A handheld tilt exposes the hidden cost of winning. Keep both the success and the failure in the final shot."},
	{"surprise", "Surprised Pikachu · Predictable outcome", "A completely predictable consequence treated as a shock.",
		"In an ordinary kitchen an adult deliberately takes an obvious shortcut. An immediate, harmless consequence follows. The camera holds on the absurd extent of the damage to the plan."},
	{"expectation", "Expectation vs. Reality", "A gap between the pitch and everyday use.",
		"In a lived-in apartment an optimistic adult demonstrates the ideal outcome. A matched cut repeats the exact framing with the messy real outcome. Keep the same person, props and lighting. Hold on the contrast."},
}

func All() []Reference { return append([]Reference(nil), catalog...) }

func Find(id string) (Reference, bool) {
	for _, ref := range catalog {
		if ref.ID == id {
			return ref, true
		}
	}
	return Reference{}, false
}
