import { Action, ActionPanel, Form, Icon, popToRoot, showToast, Toast } from "@raycast/api";
import { FormValidation, useForm } from "@raycast/utils";
import { defaultRecipient, Recipient, sendNote } from "./api";

interface NoteForm {
  body: string;
  subject: string;
  recipient: string;
  attachments: string[];
}

export default function Command() {
  const { handleSubmit, itemProps } = useForm<NoteForm>({
    initialValues: { recipient: defaultRecipient(), attachments: [] },
    validation: { body: FormValidation.Required },
    async onSubmit(values) {
      const toast = await showToast({ style: Toast.Style.Animated, title: "Sending note…" });
      try {
        await sendNote({
          body: values.body,
          subject: values.subject,
          recipient: values.recipient as Recipient,
          attachments: values.attachments,
        });
        toast.style = Toast.Style.Success;
        toast.title = "Note sent";
        await popToRoot();
      } catch (error) {
        toast.style = Toast.Style.Failure;
        toast.title = "Failed to send note";
        toast.message = error instanceof Error ? error.message : String(error);
      }
    },
  });

  return (
    <Form
      actions={
        <ActionPanel>
          <Action.SubmitForm title="Send Note" icon={Icon.Envelope} onSubmit={handleSubmit} />
        </ActionPanel>
      }
    >
      <Form.TextArea title="Note" placeholder="Write your note…" enableMarkdown {...itemProps.body} />
      <Form.TextField title="Subject" placeholder="Optional; derived from the note when empty" {...itemProps.subject} />
      <Form.Dropdown title="Recipient" {...itemProps.recipient}>
        <Form.Dropdown.Item value="private" title="Private" icon={Icon.House} />
        <Form.Dropdown.Item value="work" title="Work" icon={Icon.Building} />
      </Form.Dropdown>
      <Form.FilePicker
        title="Attachments"
        allowMultipleSelection
        canChooseDirectories={false}
        {...itemProps.attachments}
      />
    </Form>
  );
}
