// Guidance only. Delivery validation stays in the editor and sender.
export function campaignWarnings(form, checks) {
  const warnings = [];
  const add = (step, message, index) => warnings.push({ step, message, index });
  const subjects = [['Subject', form.subject], ['Subject B', form.testEnabled && form.subjectB],
    ['Resend subject', form.resendDays && form.resendSubject, 0]];
  if (form.resendDays) (form.deliveryRules?.steps || []).forEach((step, i) => {
    subjects.push([`Follow-up ${i + 2} subject`, step.subject, i + 1]);
  });
  for (const [label, subject, index] of subjects) {
    if (!subject) continue;
    const step = index === undefined ? 'campaign' : 'review';
    if (Array.from(subject.trim()).length > 70) add(step, `${label} may be cut off. Put the most important words first.`, index);
    if (/^(test|untitled|your subject here)$/i.test(subject.trim())) add(step, `${label} looks like a placeholder. Replace it before sending.`, index);
  }
  const preview = form.preheader?.trim();
  if (!preview) add('campaign', 'Add preview text to control what appears next to the subject in the inbox.');
  else if (subjects.some(([, subject]) => subject && subject.trim() === preview)) add('campaign', 'Preview text repeats a subject. Use it to add a detail.');
  else if (Array.from(preview).length > 150) add('campaign', 'Preview text may be cut off. Move key details to the beginning.');
  if (!checks) return warnings;
  const { invalidLinks, invalidImages, missingAlt, missing, duplicate, recent } = checks;
  if (checks.renderFailed) {
    add('content', 'The sample email could not render. Preview it to check template variables and formatting.');
  } else {
    if (form.testEnabled && form.subjectSettings?.metric === 'clicks' && checks.trackedLink === false) {
      add('content', 'No tracked link found in the sample email. Enable link tracking or change how the winner is selected.');
    }
    if (invalidLinks) add('content', `Links to fix (${invalidLinks}). Replace empty, relative or invalid destinations with complete URLs.`);
    if (invalidImages) add('content', `Images to fix (${invalidImages}). Check for missing sources or incomplete URLs.`);
    if (missingAlt) add('content', `Images without alt text (${missingAlt}). Describe meaningful images and use alt="" for decoration.`);
    if (!checks.unsubscribe) add('content', 'No unsubscribe link found. Add a link to {{ UnsubscribeURL }} in the email or its template.');
  }
  if (missing) add('content', `Recipients missing personalization data (${missing}). Check the variables in your message and subjects for fallback values.`);
  if (duplicate) add('audience', `Potential duplicate. Recipients sent the same subject and body in the last 7 days (${duplicate}).`);
  if (checks.fatigue) add('audience', `Audience fatigue risk. Recipients sent at least 3 campaign emails in the last 7 days across accessible campaigns (${checks.fatigue}). Consider a longer gap or a smaller audience.`);
  if (recent) add('audience', `Recipients emailed in the last 24 hours (${recent}). Consider narrowing the audience or scheduling later.`);
  return warnings;
}
