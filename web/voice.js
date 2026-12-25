(() => {
  "use strict";
  const escape = value => String(value ?? "").replace(/[&<>"']/g, ch =>
    ({"&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;", "'": "&#39;"})[ch]);
  window.voiceView = ({Voice: v}) => {
    if (!v) return "";
    const metric = (value, label) => `<div><dt>${escape(label)}</dt><dd>${escape(value)}</dd></div>`;
    const preferences = v.Preferences || [];
    const facts = v.Samples ? `<dl class="cv-metrics">
      ${metric(v.MedianWords,"Typical word count")}
      ${metric(v.SentenceWords,"Words per sentence")}
      ${metric(v.QuestionEnds+" / "+v.Samples,"End in a question")}
      ${metric(v.FirstPerson+" / "+v.Samples,"Use first person")}
    </dl>` : '<p class="cv-note">The demo uses fictional writing samples.</p>';
    const summary = v.Samples ? `${escape(v.Samples)} usable ${v.Samples === 1 ? "sample" : "samples"}${v.Skipped ? " · " + escape(v.Skipped) + " skipped" : ""} · ${escape(v.Confidence)} confidence` : "Waiting for examples";
    return `<section class="cv-voice" aria-label="Writing profile">
      <div class="row"><h3>Your writing profile</h3><span class="cv-score">${summary}</span></div>
      ${facts}
      <details ${preferences.length ? "open" : ""}>
        <summary>Approved edits · ${escape(v.Edits)} ${v.Edits===1?"post":"posts"}</summary>
        ${preferences.map(p => `<div class="row cv-vote"><strong>${escape(p.Label)}</strong><span>${escape(p.Count)} edits</span></div>`).join("")}
        <p class="cv-note">Circle looks for changes repeated across at least two approved posts in the past 90 days. Private messages, email and denied drafts stay out of the profile.</p>
        <p class="cv-note">Word counts are medians. Confidence depends on how many distinct English examples are available. Five give a moderate signal and twelve give a stronger one. The author’s own words give the strongest signal.</p>
      </details>
    </section>`;
  };
})();
