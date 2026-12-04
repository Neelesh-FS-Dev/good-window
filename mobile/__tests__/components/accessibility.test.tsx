import { render, screen } from "@testing-library/react-native";
import { Button } from "@/components/Button";
import { HourRow } from "@/components/HourRow";
import { ScoreBadge } from "@/components/ScoreBadge";
import { StatusBanner } from "@/components/StatusBanner";
import type { HourScore } from "@/api/types";

const hour = (over: Partial<HourScore> = {}): HourScore => ({
  time: "2026-12-05T20:00:00+05:30", score: 85, rating: "great", partial: false,
  reasons: [], factors: null, sunrise: "", sunset: "", ...over,
});

it("a score is announced with its rating word, not only its colour", () => {
  render(<ScoreBadge score={85} rating="great" />);
  expect(screen.getByLabelText("Great, 85 out of 100")).toBeTruthy();
  expect(screen.getByText("Great 85")).toBeTruthy();
});

it("an hour row reads as one item with time, rating and reasons", () => {
  render(<HourRow hour={hour({ score: 30, rating: "poor", reasons: [{ code: "rain", message: "Rain likely" }] })} />);
  expect(screen.getByLabelText("8 PM: Poor, 30 out of 100. Rain likely")).toBeTruthy();
});

it("notes missing air quality in the row", () => {
  render(<HourRow hour={hour({ partial: true })} />);
  expect(screen.getByText("Air quality unavailable")).toBeTruthy();
});

it("buttons are labelled, have the button role and are at least 44pt tall", () => {
  render(<Button label="Save activities" onPress={() => {}} />);
  const btn = screen.getByRole("button", { name: "Save activities" });
  const style = Array.isArray(btn.props.style) ? Object.assign({}, ...btn.props.style.flat()) : btn.props.style;
  expect(style.minHeight).toBeGreaterThanOrEqual(44);
});

it("a busy button is announced as busy and cannot be pressed twice", () => {
  const onPress = jest.fn();
  render(<Button label="Save" busy onPress={onPress} />);
  const btn = screen.getByRole("button", { name: "Save" });
  expect(btn.props.accessibilityState).toMatchObject({ busy: true, disabled: true });
});

it("the offline banner is a live alert that states when the data was saved", () => {
  render(<StatusBanner savedAt="2026-12-04T10:05:00.000Z" />);
  expect(screen.getByRole("alert")).toBeTruthy();
  expect(screen.getByText(/Offline\. Showing the forecast saved at/)).toBeTruthy();
});
