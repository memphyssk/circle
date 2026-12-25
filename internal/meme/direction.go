package meme

// SceneLimit includes the editable action, performance and set notes.
const SceneLimit = 1200

// The reference controls the framing. The writer supplies the post-specific
// action. Never spend the last two seconds on a reaction to an unseen gag.
type beats struct {
	setup, turn, payoff string
}

var cuts = map[string]beats{
	"observed": {
		"Hold a candid view of one familiar situation.",
		"Let a small choice or a brief answer change the meaning.",
		"Stay on the telling detail, then cut before anyone explains it.",
	},
	"office": {
		"Across the shared desks, catch a brisk employee trying to finish one task. Plant the detail that will come back to bite them.",
		"Follow the shortcut in one loose handheld move. Let a second worker treat the absurd new rule as completely routine.",
		"Hold the original work and the extra work side by side. Leave the viewer to notice.",
	},
	"buttons": {
		"Overhead, show the operator's goal and what each worn control appears to do.",
		"Follow the hovering hand as the operator commits to an ingenious dodge.",
		"Reveal the ridiculous cost of that choice in the same frame as the controls. Hold on the evidence.",
	},
	"distracted": {
		"Track backward with the pair in step. Establish the one responsibility they are carrying between them.",
		"Keep all roles visible as the distraction turns one person's head, then changes their path.",
		"Hold wide as the neglected responsibility catches up with them in a concrete, ironic way. Let the partner notice last.",
	},
	"fine": {
		"Open tight on an ordinary cafe ritual with one tiny warning at the edge.",
		"Ease out to show how keeping the ritual going makes the harmless problem bigger.",
		"Reveal the ludicrous adjustment now needed for one calm sip. Keep the whole contraption visible.",
	},
	"meeting": {
		"Look down the conference table at the one obstacle keeping people from their work.",
		"Follow a colleague demonstrating a painfully simple fix. All the nodding stops.",
		"Let management put the fix through the very process it removed. Frame both the simple solution and the new burden.",
	},
	"same": {
		"Frame both couriers and the disputed object in one symmetrical wide shot.",
		"Each confidently sends the problem to the other. Let the matching gestures establish a pattern.",
		"Expose what their combined effort actually achieved. Hold the evidence between the two pointing hands.",
	},
	"butterfly": {
		"Establish the guide, a visitor and the object whose purpose seems obvious.",
		"Follow the guide confidently acting on the wrong classification.",
		"Show the absurd but logical result of taking that claim literally. Keep the guide proudly presenting it.",
	},
	"dominoes": {
		"Frame the smallest cause and the thing meant to be protected along one sightline.",
		"Track the short chain of increasingly disproportionate, harmless consequences at bench level.",
		"Let the last link undo the original aim. Stay on the visual callback as the last tap dies away.",
	},
	"waiting": {
		"Lock a wide shot on the waiting-room chair, the door and a clue to the supposedly quick errand.",
		"Match cut on the same action as time passes. Exaggerate one accumulating detail.",
		"Reveal what finally arrives or who is now doing the waiting. Keep the original clue in view so the reversal reads.",
	},
	"handshake": {
		"Face two unlikely allies across the shared obstacle, their sleeves and tools distinct.",
		"Follow their sudden agreement into an emphatic handshake.",
		"Pull back to expose the absurd consequence of joining forces, with their hands still firmly clasped.",
	},
	"success": {
		"Show the real goal and the tiny measure of success in the same shot.",
		"Follow the person taking a shortcut to hit that target.",
		"Tilt to reveal how the perfect score has physically defeated the goal. Hold the evidence of both together.",
	},
	"surprise": {
		"Keep the kitchen shortcut and a clear warning visible at counter height.",
		"Show the adult deliberately ignoring the warning. Give the audience a moment to predict the result.",
		"Go one ridiculous but plausible step beyond that prediction. Keep the cause and result in frame before the startled double take.",
	},
	"expectation": {
		"Lock the camera on a smooth demonstration of the promised result.",
		"Match cut on the same gesture to show how it works in practice.",
		"Reveal the absurd hidden effort sustaining the illusion. Repeat the proud gesture as a callback, then cut.",
	},
}

func (r Reference) ShotPlan() string {
	b := cuts[r.ID]
	return "0–2s. " + b.setup + " 2–4s. " + b.turn + " 4–6s. " + b.payoff
}
