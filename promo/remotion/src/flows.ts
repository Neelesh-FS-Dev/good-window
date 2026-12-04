// The three live-app flows shown in beat 3. Steps match promo/facts.json flows_on_screen and
// the real screens in mobile/app. Each flow is one recording: promo/raw/<flowId>.mp4.
export type Flow = {
  beatId: string; // beat id in promo/script/beats.json
  flowId: string; // matches promo/cursor-path.json flows[].id
  title: string; // on-screen title (matches beats.json on_screen_caption)
  steps: string[]; // shown on the DRAFT slate only
};

export const flows: Flow[] = [
  {
    beatId: "b3a-add-place",
    flowId: "flow-1-add-place",
    title: "Add a place: search, then pick a result",
    steps: [
      "Places: tap 'Add a place'",
      "Type a city (placeholder 'For example, Pune')",
      "Tap a search result",
      "The forecast opens for the saved place",
    ],
  },
  {
    beatId: "b3b-forecast",
    flowId: "flow-2-forecast-activities",
    title: "48-hour forecast, one score per activity",
    steps: [
      "Forecast: 'Best window' card",
      "Tap Run, Cycle or Outdoor dining",
      "Hourly rows update for that activity",
    ],
  },
  {
    beatId: "b3c-alert",
    flowId: "flow-3-alert",
    title: "Alerts for a place, per activity",
    steps: [
      "Forecast: tap 'Alerts for <place>'",
      "Tap 'Alert me for Walking'",
      "'Alert created for walking.' appears",
    ],
  },
];
