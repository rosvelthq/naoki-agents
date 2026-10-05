/** UI shape shared by the ask panel. The server is the source of pending asks. */
export type AskUserQuestion = {
  kind: "confirm" | "choice";
  question: string;
  options: string[];
  allowCustom: boolean;
  toolCallId?: string;
};
