import { LaunchProps, showHUD, showToast, Toast } from "@raycast/api";
import { defaultRecipient, Recipient, sendNote } from "./api";

export default async function Command(props: LaunchProps<{ arguments: Arguments.QuickNote }>) {
  const { note, recipient } = props.arguments;
  try {
    await sendNote({
      body: note,
      recipient: (recipient || defaultRecipient()) as Recipient,
    });
    await showHUD("Note sent");
  } catch (error) {
    await showToast({
      style: Toast.Style.Failure,
      title: "Failed to send note",
      message: error instanceof Error ? error.message : String(error),
    });
  }
}
