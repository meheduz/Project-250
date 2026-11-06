"use client";

import { dateTime, label } from "../../../lib/format";
import { useSession } from "../../../lib/session";
import { hasRole, reviewerRoles, roleLabels, roles, type Notification } from "../../../lib/types";
import { ActionButton, RecordForm } from "../../forms";
import { Records } from "../../resource";
import { PageHeader } from "../../ui";

export default function NotificationsPage() {
  const admin = hasRole(useSession().data?.role, reviewerRoles);
  return (
    <>
      <PageHeader eyebrow="Inbox" title="Notifications" action={<ActionButton change={{ path: "/notifications/read-all" }}>Mark all read</ActionButton>} />
      {admin ? (
        <RecordForm
          title="Send an announcement"
          submitLabel="Send"
          fields={[
            { name: "title", label: "Title" },
            { name: "role", label: "To", type: "select", optional: true, hint: "Leave unchosen to reach everyone.", options: roles.map((role) => ({ value: role, label: roleLabels[role] })) },
            { name: "message", label: "Message", type: "textarea" },
          ]}
          submit={(body) => ({ path: "/announcements", body })}
        />
      ) : null}
      <Records<Notification>
        noun="notification"
        path="/notifications"
        removePath={(row) => `/notifications/${row.id}`}
        columns={[
          {
            label: "Message",
            render: (row) => (
              <div className="max-w-xl">
                <p className={row.read_at ? "text-slate-600" : "font-semibold text-slate-900"}>
                  {row.read_at ? null : <span className="mr-2 inline-block size-2 rounded-full bg-indigo-600" role="img" aria-label="Unread" />}
                  {row.title}
                </p>
                <p className="text-xs">{row.message}</p>
              </div>
            ),
          },
          { label: "Kind", render: (row) => label(row.kind) },
          { label: "Received", render: (row) => dateTime(row.created_at) },
        ]}
        actions={(row) => (row.read_at ? null : <ActionButton change={{ path: `/notifications/${row.id}/read` }}>Mark read</ActionButton>)}
      />
    </>
  );
}
