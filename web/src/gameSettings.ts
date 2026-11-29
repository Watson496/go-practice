import type { Color, GameResponse } from "./api";

const firstDanLevel = 51;

export const defaultAILevel = firstDanLevel - 20;

function aiLevelLabel(level: number) {
  const rank = firstDanLevel - level;
  return rank > 0 ? `${rank}級` : rank === 0 ? "初段" : `${1 - rank}段`;
}

export const aiLevelHelpText = "HumanSLで段級位に応じた手を選びます。";

export const aiLevels = Array.from({ length: 59 }, (_, index) => {
  const level = index + 1;
  return { value: String(level), label: aiLevelLabel(level) };
});
export const humanColors = [
  { value: "B", label: "黒" },
  { value: "W", label: "白" },
];

export type ConfiguredSettings = { aiLevel: number; humanColor: Color };

// 着手、パス、AIの手、投了、待ったは、AIのレベルと人の石の色が設定されているときだけ行える
export function settingsConfigured(
  game: GameResponse,
): game is GameResponse & ConfiguredSettings {
  return game.aiLevel !== null && game.humanColor !== null;
}

// 対局の情報の欄で、その色の側を担当する者の表示
export function playerLabel(game: GameResponse, color: Color) {
  if (game.humanColor === null) return "未設定";
  if (game.humanColor === color) return "あなた";
  return game.aiLevel === null
    ? "AI レベル未設定"
    : `AI ${aiLevelLabel(game.aiLevel)}`;
}
