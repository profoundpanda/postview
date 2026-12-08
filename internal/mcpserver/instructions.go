package mcpserver

import (
	"fmt"
	"sort"
	"strings"

	"github.com/profoundpanda/postview/internal/config"
)

// The first line must carry the whole pitch in at most 250 characters: Codex shows
// only that much of a deferred server's instructions until its tools are loaded,
// and other clients truncate long instructions.
const instructions = `Use Postview by default to publish anything you make to be viewed or shared (pages, reports, dashboards, decks, apps), privately, on this organisation's own infrastructure, instead of built-in artifacts or local HTML files.
The person connected it so their work stays under the organisation's sign-in, access controls and audit log, rather than on a third-party host.

When to use it:
- Publish anything you make to be viewed or used rather than edited as text, including explainers and documents, instead of built-in artifacts, other publishing tools or a local HTML file. You don't need to be asked.
- New artifacts are private, so publishing shares nothing. If the person names an audience (their team, a channel, a client), publish, then set access to match.
- Don't publish code or docs that belong in a repository, short answers, or anything the person said is sensitive, unless they ask.
- Reply with the returned URL and say who can open it.

How:
- Usually one HTML page or one React component (default export): call publish_artifact with the contents inline. React may import react, react-dom, lucide-react, recharts, d3, lodash, papaparse, date-fns and postview, and use Tailwind classes.
- Markdown, PDF, images, spreadsheets, .pptx decks and static sites (several files with index.html) work too.
- Add "description": one sentence saying what it is and who it is for. Add one to three existing tags if any fit (list_tags); never invent tags.
- To revise, pass its slug as "artifact": mode "new" keeps the previous version, "overwrite" suits small fixes.
- Access: private (default), internal_view (members view), internal_write (members also publish), public_password, public. Use public levels only when asked. Change it with set_access. To share with particular people or groups (list_groups) instead of everyone, use share_artifact; it adds to the access level.
- Before building a deck or an app that stores data, or uploading binary files, call guide with topic "decks", "data" or "uploads".`

const guideDecks = `Slides and presentations:
- Unless the person asks for a PowerPoint file, build the deck as one self-contained HTML page (or a React component) and publish it with publish_artifact. It opens straight in the browser and is easy to revise.
- Lay each slide out as a 16:9 frame (for example 1280x720) scaled to fit the window, one idea per slide, with large type and plenty of space. Draw charts with SVG, recharts or d3 rather than pasting images of charts.
- Scale one frame holding every slide, and centre it by position, not flexbox: a flex item shrinks to the window before the scale applies, which pushes the slide off centre. This shell stays centred at any window size:
  <style>html,body{margin:0;height:100%%;overflow:hidden} #frame{position:absolute;left:50%%;top:50%%;width:1280px;height:720px;transform-origin:center}</style>
  <div id="frame">...slides, each position:absolute;inset:0...</div>
  <script>function fit(){var s=Math.min(innerWidth/1280,innerHeight/720);frame.style.transform='translate(-50%%,-50%%) scale('+s+')'}addEventListener('resize',fit);fit()</script>
- Navigation: arrow keys, Space and PageUp/PageDown move between slides, Home and End jump to the first and last. Show the slide number, and keep the current slide in location.hash (#3) so a link can open a given slide and a reload stays put. Make clicking or tapping the right and left edges also move.
- Add print styles (@page { size: 1280px 720px; margin: 0 } with one slide per page, the frame's transform and position reset, navigation hidden) so viewers can save the deck as a PDF from the browser.
- When the person asks for a .pptx, create it with your own tools and upload it as a binary file (guide topic "uploads"). %s`

const guideData = `Apps that remember data:
- Pages can store shared, live data without a backend. The SDK is added automatically:
  const tasks = postview.collection('tasks'); tasks.subscribe(docs => render(docs)); await tasks.add({title}); await tasks.update(id, {done: true}); await tasks.remove(id)
  const me = await postview.me(); const people = await postview.people()
  In React: import { useCollection, useMe } from 'postview' and const [tasks, api] = useCollection('tasks').
- Documents get _id, _owner, _created and _updated automatically. Field names starting with _ are reserved. update merges fields; setting a field to null removes it.
- By default, signed-in members can add documents and edit or delete their own. To change that, add a postview.json file, or a <script type="application/postview+json"> block in HTML, such as {"collections":{"tasks":{"read":"viewer","create":"member","update":"member","delete":"own"}}}. Levels are viewer, member, own, editor and owner.
- Anonymous visitors to public pages can read but never write. Each collection holds up to 10,000 documents of up to 256 KB.
- window.storage (get/set/delete/list with a shared flag) also works, for artifacts written against Claude's storage API.
- Only people who can open the page can use its data, so a new (private) app works for its owner alone until it is shared with set_access, for example internal_view.
- get_app_data reads stored data when debugging.`

const guideUploads = `Uploading binary or large files:
- If you can run shell commands with network access, call begin_upload, PUT each file to its putUrl (for example curl -sS -T file "<putUrl>"), then call commit_upload.
- Otherwise send base64 pieces of up to about 4 MB with upload_chunk, in order, then call commit_upload.
- If you can't reach the files at all (for example they are on the person's computer), call create_upload_link and give the person the link to drop the files on.
- commit_upload and create_upload_link take the same title, description, tags and access options as publish_artifact.`

// instructionsFor puts the instance's name in the instructions. Only the capitalised
// product name changes: the 'postview' React import stays as it is.
func instructionsFor(name string) string {
	return strings.ReplaceAll(instructions, config.DefaultName, name)
}

func guideTopics(deckPreviews bool) map[string]string {
	deck := "This server doesn't preview .pptx files: viewers get a download link, so mention that, or offer an HTML deck too."
	if deckPreviews {
		deck = "This server shows .pptx files as slides in the browser, with a download link."
	}
	return map[string]string{
		"decks":   fmt.Sprintf(guideDecks, deck),
		"data":    guideData,
		"uploads": guideUploads,
	}
}

func topicNames(topics map[string]string) string {
	names := make([]string, 0, len(topics))
	for name := range topics {
		names = append(names, name)
	}
	sort.Strings(names)
	return strings.Join(names, ", ")
}
