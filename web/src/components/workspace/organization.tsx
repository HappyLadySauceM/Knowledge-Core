"use client";
import { useState } from "react";
import { MailPlus, Network, Plus, Users } from "lucide-react";
import { useDemo } from "../prototype-context";
import { Button } from "../ui/button";
import { Input } from "../ui/input";
import { Badge } from "../ui/badge";
import {
  Avatar,
  Checks,
  Field,
  ListPager,
  memberStates,
  Modal,
  ModuleEmpty,
  ModulePage,
  Panel,
  roleNames,
  Selection,
  useAction,
} from "./common";
import type { Department, Member } from "@/lib/demo/types";

export function OrganizationPage() {
  const { state, store } = useDemo(),
    action = useAction();
  const [tab, setTab] = useState("members"),
    [query, setQuery] = useState(""),
    [kind, setKind] = useState("all"),
    [role, setRole] = useState("all"),
    [status, setStatus] = useState("all"),
    [department, setDepartment] = useState("all"),
    [page, setPage] = useState(1);
  const [member, setMember] = useState<Member | null>(null),
    [dept, setDept] = useState<Department | null>(null),
    [inviting, setInviting] = useState(false),
    [email, setEmail] = useState(""),
    [inviteRole, setInviteRole] = useState<"admin" | "member">("member");
  const actor = store.actor(),
    manage = store.canManage();
  const members =
    state.scenario === "empty"
      ? []
      : state.members.filter(
          (m) =>
            (kind === "all" || m.kind === kind) &&
            (role === "all" || m.role === role) &&
            (status === "all" || m.status === status) &&
            (department === "all" || m.departments.includes(department)) &&
            `${m.name} ${m.email}`.toLowerCase().includes(query.toLowerCase()),
        );
  const deptOptions = state.departments.map((d) => ({
    value: d.id,
    label: d.name,
  }));
  function depth(d: Department) {
    let n = 0,
      p = d.parent;
    const seen = new Set<string>();
    while (p && !seen.has(p)) {
      seen.add(p);
      n++;
      p = state.departments.find((d) => d.id === p)?.parent ?? "";
    }
    return Math.min(n, 4);
  }
  const ordered: Department[] = [];
  function visit(parent: string) {
    state.departments
      .filter((d) => d.parent === parent)
      .forEach((d) => {
        ordered.push(d);
        visit(d.id);
      });
  }
  visit("");
  return (
    <ModulePage
      title="组织管理"
      description="人和 Agent 在同一个组织中协作。组织角色决定管理能力，资源授权决定实际访问范围。"
      message={action.message}
      actions={
        <Button size="sm" disabled={!manage} onClick={() => setInviting(true)}>
          <MailPlus className="size-4" />
          邀请成员
        </Button>
      }
    >
      <div className="grid gap-3 sm:grid-cols-3">
        {[
          [
            Users,
            "组织成员",
            state.members.filter((m) => m.status !== "removed").length,
          ],
          [Network, "部门", state.departments.length],
          [
            MailPlus,
            "待接受邀请",
            state.invitations.filter((i) => i.status === "pending").length,
          ],
        ].map(([Icon, label, count]) => {
          const Component = Icon as typeof Users;
          return (
            <div
              key={String(label)}
              className="flex items-center gap-3 rounded-xl border bg-card p-4"
            >
              <Component className="size-5 text-primary" />
              <div>
                <p className="text-xs text-muted-foreground">{String(label)}</p>
                <p className="mt-1 text-xl font-semibold">{String(count)}</p>
              </div>
            </div>
          );
        })}
      </div>
      <div className="flex gap-2 border-b pb-3">
        {[
          ["members", "成员"],
          ["departments", "部门"],
          ["invitations", "邀请"],
        ].map(([id, name]) => (
          <Button
            key={id}
            size="sm"
            aria-pressed={tab === id}
            variant={tab === id ? "default" : "ghost"}
            onClick={() => setTab(id)}
          >
            {name}
          </Button>
        ))}
      </div>
      {tab === "members" && (
        <>
          <div className="grid gap-3 sm:grid-cols-2 xl:grid-cols-5">
            <Field label="搜索成员">
              <Input
                value={query}
                placeholder="名称或邮箱"
                onChange={(e) => {
                  setQuery(e.target.value);
                  setPage(1);
                }}
              />
            </Field>
            <Selection
              label="成员类型"
              value={kind}
              onChange={(v) => {
                setKind(v);
                setPage(1);
              }}
              options={[
                { value: "all", label: "全部身份" },
                { value: "human", label: "人类" },
                { value: "agent", label: "Agent" },
              ]}
            />
            <Selection
              label="组织角色"
              value={role}
              onChange={(v) => {
                setRole(v);
                setPage(1);
              }}
              options={[
                { value: "all", label: "全部角色" },
                ...Object.entries(roleNames).map(([value, label]) => ({
                  value,
                  label,
                })),
              ]}
            />
            <Selection
              label="成员状态"
              value={status}
              onChange={(v) => {
                setStatus(v);
                setPage(1);
              }}
              options={[
                { value: "all", label: "全部状态" },
                ...Object.entries(memberStates).map(([value, label]) => ({
                  value,
                  label,
                })),
              ]}
            />
            <Selection
              label="所属部门"
              value={department}
              onChange={(v) => {
                setDepartment(v);
                setPage(1);
              }}
              options={[{ value: "all", label: "全部部门" }, ...deptOptions]}
            />
          </div>
          {!members.length ? (
            <ModuleEmpty title="没有匹配的成员" />
          ) : (
            <div className="overflow-hidden rounded-xl border bg-card">
              {members.slice((page - 1) * 8, page * 8).map((m) => (
                <button
                  key={m.id}
                  onClick={() => setMember(structuredClone(m))}
                  className="flex w-full flex-wrap items-center gap-3 border-b p-4 text-left last:border-0 hover:bg-muted/50"
                >
                  <Avatar member={m} />
                  <span className="min-w-0 flex-1">
                    <span className="block text-sm font-medium">{m.name}</span>
                    <span className="mt-1 block break-all text-xs text-muted-foreground">
                      {m.kind === "agent" ? "Agent · 独立组织身份" : m.email}
                    </span>
                  </span>
                  <span className="hidden text-xs text-muted-foreground lg:block">
                    {m.departments
                      .map(
                        (id) =>
                          state.departments.find((d) => d.id === id)?.name,
                      )
                      .join("、") || "未分配部门"}
                  </span>
                  <Badge variant="secondary">{roleNames[m.role]}</Badge>
                  <span className="text-xs text-muted-foreground">
                    {memberStates[m.status]}
                  </span>
                </button>
              ))}
            </div>
          )}
          <ListPager total={members.length} page={page} onChange={setPage} />
        </>
      )}
      {tab === "departments" && (
        <>
          <div className="flex justify-end">
            <Button
              variant="outline"
              size="sm"
              disabled={!manage}
              onClick={() =>
                setDept({ id: crypto.randomUUID(), name: "", parent: "" })
              }
            >
              <Plus className="size-4" />
              新建部门
            </Button>
          </div>
          {state.scenario === "empty" ? (
            <ModuleEmpty />
          ) : (
            <Panel title="部门树">
              <div className="space-y-2">
                {ordered.map((d) => (
                  <button
                    key={d.id}
                    onClick={() => setDept({ ...d })}
                    className="flex w-full items-center justify-between gap-2 rounded-lg border p-3 text-left hover:bg-muted"
                  >
                    <span
                      className="flex items-center gap-2 text-sm"
                      style={{ paddingLeft: depth(d) * 16 }}
                    >
                      <Network className="size-4 shrink-0 text-primary" />
                      {d.name}
                    </span>
                    <span className="text-xs text-muted-foreground">
                      {
                        state.members.filter((m) =>
                          m.departments.includes(d.id),
                        ).length
                      }{" "}
                      位成员
                    </span>
                  </button>
                ))}
              </div>
            </Panel>
          )}
        </>
      )}
      {tab === "invitations" && (
        <Panel title="邀请记录 · 不发送真实邮件">
          {state.scenario === "empty" ? (
            <ModuleEmpty />
          ) : (
            <div className="space-y-3">
              {state.invitations.map((i) => (
                <div
                  key={i.id}
                  className="flex flex-wrap items-center justify-between gap-3 rounded-lg border p-4"
                >
                  <div className="min-w-0">
                    <p className="break-all text-sm font-medium">{i.email}</p>
                    <p className="mt-1 text-xs text-muted-foreground">
                      {roleNames[i.role]} ·{" "}
                      {
                        {
                          pending: "待接受",
                          accepted: "已接受",
                          revoked: "已撤销",
                          expired: "已过期",
                        }[i.status]
                      }
                    </p>
                  </div>
                  {i.status === "pending" && (
                    <div className="flex gap-2">
                      <Button
                        size="sm"
                        variant="outline"
                        disabled={!manage || action.busy}
                        onClick={() =>
                          action.run(() =>
                            store.resolveInvitation(i.id, "revoked"),
                          )
                        }
                      >
                        撤销
                      </Button>
                      <Button
                        size="sm"
                        disabled={!manage || action.busy}
                        onClick={() =>
                          action.run(
                            () => store.resolveInvitation(i.id, "accepted"),
                            "邀请已模拟接受，成员已加入组织。",
                          )
                        }
                      >
                        模拟接受
                      </Button>
                    </div>
                  )}
                </div>
              ))}
            </div>
          )}
        </Panel>
      )}
      <Modal
        open={Boolean(member)}
        title="成员详情与权限"
        onClose={() => setMember(null)}
      >
        {member && (
          <div className="space-y-4">
            <div className="flex items-center gap-3">
              <Avatar member={member} />
              <div>
                <p className="font-semibold">{member.name}</p>
                <p className="text-xs text-muted-foreground">
                  {member.kind === "agent"
                    ? "Agent 的职责提示词不授予权限"
                    : member.email}
                </p>
              </div>
            </div>
            <Selection
              label="授权角色"
              value={member.role}
              onChange={(v) =>
                setMember({ ...member, role: v as Member["role"] })
              }
              disabled={member.role === "owner" || !manage}
              options={Object.entries(roleNames).map(([value, label]) => ({
                value,
                label,
              }))}
            />
            <Selection
              label="状态"
              value={member.status}
              onChange={(v) =>
                setMember({ ...member, status: v as Member["status"] })
              }
              options={Object.entries(memberStates).map(([value, label]) => ({
                value,
                label,
              }))}
              disabled={member.role === "owner" || !manage}
            />
            <Checks
              label="部门分配"
              values={member.departments}
              options={state.departments}
              onChange={(v) =>
                setMember({
                  ...member,
                  departments: v,
                  primary: v.includes(member.primary)
                    ? member.primary
                    : (v[0] ?? ""),
                })
              }
            />
            <Selection
              label="主部门"
              value={member.primary}
              onChange={(v) => setMember({ ...member, primary: v })}
              options={
                member.departments.length
                  ? deptOptions.filter((o) =>
                      member.departments.includes(o.value),
                    )
                  : [{ value: "", label: "未分配" }]
              }
            />
            {member.kind === "agent" && (
              <p className="rounded-lg bg-muted p-3 text-xs leading-6">
                文档、文件和工具范围在 Agent
                管理中配置。停用成员将阻止后续模拟执行。
              </p>
            )}
            <p className="text-xs text-muted-foreground">
              所有者不能通过此页面降级、停用或移除。管理员只能管理普通成员。
            </p>
            {action.message && (
              <p role="status" className="text-sm text-accent-foreground">
                {action.message}
              </p>
            )}
            <Button
              disabled={!manage || member.role === "owner" || action.busy}
              onClick={async () => {
                if (await action.run(() => store.updateMember(member)))
                  setMember(null);
              }}
            >
              保存成员
            </Button>
          </div>
        )}
      </Modal>
      <Modal
        open={Boolean(dept)}
        title="部门设置"
        onClose={() => setDept(null)}
      >
        {dept && (
          <div className="space-y-4">
            <Field label="部门名称">
              <Input
                value={dept.name}
                onChange={(e) => setDept({ ...dept, name: e.target.value })}
              />
            </Field>
            <Selection
              label="父部门"
              value={dept.parent}
              onChange={(v) => setDept({ ...dept, parent: v })}
              options={[{ value: "", label: "根部门" }, ...deptOptions]}
            />
            <p className="text-xs leading-6 text-muted-foreground">
              禁止移入自身或子部门。删除前须清空子部门与成员分配。
            </p>
            {action.message && (
              <p role="status" className="text-sm">
                {action.message}
              </p>
            )}
            <div className="flex gap-2">
              <Button
                disabled={!manage || action.busy}
                onClick={async () => {
                  if (await action.run(() => store.saveDepartment(dept)))
                    setDept(null);
                }}
              >
                保存部门
              </Button>
              {state.departments.some((d) => d.id === dept.id) && (
                <Button
                  variant="outline"
                  disabled={!manage || action.busy}
                  onClick={async () => {
                    if (
                      window.confirm("确定删除这个部门吗？") &&
                      (await action.run(() => store.deleteDepartment(dept.id)))
                    )
                      setDept(null);
                  }}
                >
                  删除部门
                </Button>
              )}
            </div>
          </div>
        )}
      </Modal>
      <Modal
        open={inviting}
        title="邀请组织成员"
        onClose={() => setInviting(false)}
      >
        <div className="space-y-4">
          <Field label="邀请邮箱">
            <Input
              type="email"
              value={email}
              placeholder="editor@example.invalid"
              onChange={(e) => setEmail(e.target.value)}
            />
          </Field>
          <Selection
            label="邀请角色"
            value={inviteRole}
            onChange={(v) => setInviteRole(v as typeof inviteRole)}
            options={[
              { value: "member", label: "成员" },
              ...(actor.role === "owner"
                ? [{ value: "admin", label: "管理员" }]
                : []),
            ]}
          />
          <p className="text-xs text-muted-foreground">
            这是邀请状态演示，不发送邮件，不生成真实凭据。
          </p>
          {action.message && (
            <p role="status" className="text-sm">
              {action.message}
            </p>
          )}
          <Button
            disabled={action.busy}
            onClick={async () => {
              if (
                await action.run(
                  () => store.invite(email, inviteRole),
                  "已创建演示邀请。",
                )
              ) {
                setInviting(false);
                setEmail("");
                setTab("invitations");
              }
            }}
          >
            创建邀请
          </Button>
        </div>
      </Modal>
    </ModulePage>
  );
}
