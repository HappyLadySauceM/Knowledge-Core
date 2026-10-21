"use client";
import { useState, type FormEvent } from "react";
import { useQuery, useQueryClient } from "@tanstack/react-query";
import { api, message, organizationPath } from "@/lib/api/client";
import { useOrganization } from "@/lib/api/queries";
import type { Department, Invitation, Member, Page } from "@/lib/api/types";
import { Button } from "../ui/button";
import { Card, CardHeader, CardTitle, CardContent } from "../ui/card";
import { AgentRoster } from "./agents";
import { Users } from "lucide-react";
const field =
  "min-h-11 max-w-full rounded-lg border border-input bg-background px-3 py-2 text-sm outline-none focus-visible:border-ring focus-visible:ring-2 focus-visible:ring-ring/20";
export function OrganizationPage() {
  const { organization, user } = useOrganization(),
    client = useQueryClient(),
    [offset, setOffset] = useState(0),
    [busy, setBusy] = useState(false),
    [error, setError] = useState(""),
    [notice, setNotice] = useState("");
  const [member, setMember] = useState<Member>(),
    [department, setDepartment] = useState<Department>(),
    [creatingDepartment, setCreatingDepartment] = useState(false);
  const root = organization ? organizationPath(organization.id) : "",
    admin = !!organization && organization.role !== "member";
  const members = useQuery({
    queryKey: ["members", user.data?.id, organization?.id, offset],
    enabled: !!organization,
    queryFn: ({ signal }) =>
      api<Page<Member>>(`${root}/members?offset=${offset}&limit=50`, {
        signal,
      }),
  });
  const departments = useQuery({
    queryKey: ["departments", user.data?.id, organization?.id],
    enabled: !!organization,
    queryFn: ({ signal }) =>
      api<Department[]>(root + "/departments", { signal }),
  });
  const invitations = useQuery({
    queryKey: ["invitations", user.data?.id, organization?.id],
    enabled: admin,
    queryFn: ({ signal }) =>
      api<Invitation[]>(root + "/invitations", { signal }),
  });
  async function run(work: () => Promise<void>) {
    if (busy) return;
    setBusy(true);
    setError("");
    setNotice("");
    try {
      await work();
      await Promise.all(
        ["members", "departments", "invitations", "organizations"].map((name) =>
          client.invalidateQueries({ queryKey: [name] }),
        ),
      );
      setNotice("操作已保存。");
    } catch (e) {
      setError(message(e));
    } finally {
      setBusy(false);
    }
  }
  function form(
    event: FormEvent<HTMLFormElement>,
    work: (data: FormData) => Promise<void>,
  ) {
    event.preventDefault();
    const data = new FormData(event.currentTarget);
    void run(() => work(data));
  }
  if (!organization) return null;
  return (
    <section className="max-w-5xl space-y-7 [&>section]:space-y-5 [&>section]:rounded-lg [&>section]:border [&>section]:bg-card [&>section]:p-6 [&>section>h2]:border-b [&>section>h2]:pb-4 sm:[&>section]:p-8">
      <h1 className="flex items-center gap-3 text-2xl font-semibold">
        <Users className="size-6 text-primary" aria-hidden="true" />
        组织管理
      </h1>
      <p className="text-sm text-muted-foreground">
        {organization.name} · 当前角色 {organization.role}
      </p>
      {error && (
        <p role="alert" className="text-destructive">
          {error}
        </p>
      )}
      {notice && <p role="status">{notice}</p>}
      <nav
        aria-label="组织设置分区"
        className="flex flex-wrap gap-2 border-b pb-5"
      >
        {[
          ["members", "成员"],
          ["departments", "部门"],
          ...(admin ? [["invitations", "邀请"]] : []),
          ...(organization.role === "owner" ? [["ownership", "所有权"]] : []),
        ].map(([id, label]) => (
          <a
            className="rounded-lg px-4 py-2.5 text-sm text-muted-foreground hover:bg-accent hover:text-foreground focus-visible:ring-2 focus-visible:ring-ring"
            href={`#organization-${id}`}
            key={id}
          >
            {label}
          </a>
        ))}
      </nav>
      {admin && (
        <Card>
          <CardHeader>
            <CardTitle>组织信息</CardTitle>
          </CardHeader>
          <CardContent>
            <form
              className="flex flex-wrap items-end gap-3"
              key={organization.name}
              onSubmit={(e) =>
                form(e, async (data) => {
                  await api(root, {
                    method: "PATCH",
                    body: { name: data.get("name") },
                  });
                })
              }
            >
              <label>
                组织名称
                <input
                  className={field + " ml-2"}
                  name="name"
                  defaultValue={organization.name}
                  required
                  maxLength={160}
                />
              </label>
              <Button disabled={busy}>保存组织名称</Button>
            </form>
          </CardContent>
        </Card>
      )}
      <section id="organization-members" className="scroll-mt-24">
        <h2 className="text-lg font-semibold">成员</h2>
        {members.error && <p role="alert">{message(members.error)}</p>}
        {members.isPending && <p>正在读取成员…</p>}
        <ul className="divide-y">
          {!members.error &&
            members.data?.items.map((m) => (
              <li
                key={m.id}
                className="flex flex-wrap items-center justify-between gap-3 py-3"
              >
                <div className="min-w-0 space-y-2 break-words">
                  <strong>{m.display_name || m.email}</strong>
                  <p className="text-sm">
                    {m.email} · {m.role} · {m.status} · 部门{" "}
                    {(m.department_ids || [])
                      .map(
                        (id) =>
                          departments.data?.find((d) => d.id === id)?.name ||
                          id,
                      )
                      .join(" / ") || "未分配"}
                  </p>
                </div>
                <div className="flex gap-2">
                  {(admin || m.user_id === user.data?.id) && (
                    <Button
                      variant="outline"
                      onClick={() =>
                        setMember({
                          ...m,
                          department_ids: [...(m.department_ids || [])],
                        })
                      }
                    >
                      编辑成员
                    </Button>
                  )}
                  {admin && m.role !== "owner" && (
                    <Button
                      variant="destructive"
                      disabled={busy}
                      onClick={() => {
                        if (window.confirm(`移除 ${m.email}？`))
                          void run(async () => {
                            await api(`${root}/members/${m.id}`, {
                              method: "DELETE",
                            });
                          });
                      }}
                    >
                      移除
                    </Button>
                  )}
                </div>
              </li>
            ))}
        </ul>
        <div className="flex gap-3">
          <Button
            variant="outline"
            disabled={!offset}
            onClick={() => setOffset(offset - 50)}
          >
            上一页成员
          </Button>
          <span>共 {members.data?.total ?? "…"} 位成员</span>
          <Button
            variant="outline"
            disabled={offset + 50 >= (members.data?.total || 0)}
            onClick={() => setOffset(offset + 50)}
          >
            下一页成员
          </Button>
        </div>
      </section>
      <AgentRoster organization={organization.id} />
      {member && !members.error && (
        <section className="space-y-3 rounded border p-4">
          <h3 className="text-lg">编辑 {member.email}</h3>
          {admin && member.role !== "owner" && (
            <form
              className="flex flex-wrap gap-3"
              onSubmit={(e) =>
                form(e, async (data) => {
                  await api(`${root}/members/${member.id}`, {
                    method: "PATCH",
                    body: {
                      role: data.get("role"),
                      status: data.get("status"),
                    },
                  });
                  setMember(undefined);
                })
              }
            >
              <label>
                角色
                <select
                  className={field}
                  name="role"
                  defaultValue={member.role}
                >
                  <option value="member">成员</option>
                  <option value="admin">管理员</option>
                </select>
              </label>
              <label>
                状态
                <select
                  className={field}
                  name="status"
                  defaultValue={member.status}
                >
                  <option value="active">启用</option>
                  <option value="suspended">停用</option>
                </select>
              </label>
              <Button disabled={busy}>保存角色和状态</Button>
            </form>
          )}
          <form
            className="space-y-3"
            onSubmit={(e) =>
              form(e, async () => {
                await api(`${root}/members/${member.id}/departments`, {
                  method: "PUT",
                  body: {
                    department_ids: member.department_ids,
                    primary_department_id: member.primary_department_id,
                  },
                });
                setMember(undefined);
              })
            }
          >
            <fieldset>
              <legend>
                所属部门（成员只能调整自己的主部门，变更归属需管理权限）
              </legend>
              {departments.data?.map((d) => (
                <label className="mr-4 inline-flex gap-2" key={d.id}>
                  <input
                    type="checkbox"
                    disabled={!admin}
                    checked={member.department_ids.includes(d.id)}
                    onChange={(e) => {
                      const ids = e.target.checked
                        ? [...member.department_ids, d.id]
                        : member.department_ids.filter((id) => id !== d.id);
                      setMember({
                        ...member,
                        department_ids: ids,
                        primary_department_id: ids.includes(
                          member.primary_department_id,
                        )
                          ? member.primary_department_id
                          : ids[0] || "",
                      });
                    }}
                  />
                  {d.name}
                </label>
              ))}
            </fieldset>
            <label>
              主部门
              <select
                className={field}
                value={member.primary_department_id}
                onChange={(e) =>
                  setMember({
                    ...member,
                    primary_department_id: e.target.value,
                  })
                }
              >
                <option value="">未分配</option>
                {member.department_ids.map((id) => (
                  <option value={id} key={id}>
                    {departments.data?.find((d) => d.id === id)?.name || id}
                  </option>
                ))}
              </select>
            </label>
            <Button disabled={busy}>保存部门</Button>
          </form>
          <Button variant="outline" onClick={() => setMember(undefined)}>
            关闭编辑
          </Button>
        </section>
      )}
      <section id="organization-departments" className="scroll-mt-24">
        <h2 className="text-lg font-semibold">部门</h2>
        {departments.error && <p role="alert">{message(departments.error)}</p>}
        <ul className="divide-y">
          {departments.data?.map((d) => (
            <li
              key={d.id}
              className="flex flex-wrap items-center justify-between py-2"
            >
              <span>
                {d.name} · 上级{" "}
                {departments.data.find((p) => p.id === d.parent_id)?.name ||
                  "根"}{" "}
                · 排序 {d.sort_order}
              </span>
              {admin && (
                <div className="flex gap-2">
                  <Button
                    variant="outline"
                    onClick={() => {
                      setDepartment(d);
                      setCreatingDepartment(true);
                    }}
                  >
                    编辑部门
                  </Button>
                  <Button
                    variant="outline"
                    disabled={busy}
                    onClick={() => {
                      if (window.confirm(`删除部门 ${d.name}？`))
                        void run(async () => {
                          await api(`${root}/departments/${d.id}`, {
                            method: "DELETE",
                          });
                        });
                    }}
                  >
                    删除部门
                  </Button>
                </div>
              )}
            </li>
          ))}
        </ul>
        {admin && (
          <Button
            onClick={() => {
              setDepartment(undefined);
              setCreatingDepartment(true);
            }}
          >
            新建部门
          </Button>
        )}
        {creatingDepartment && (
          <form
            key={department?.id || "new"}
            className="flex flex-wrap gap-3 rounded border p-4"
            onSubmit={(e) =>
              form(e, async (data) => {
                await api(
                  root +
                    "/departments" +
                    (department ? `/${department.id}` : ""),
                  {
                    method: department ? "PATCH" : "POST",
                    body: {
                      name: data.get("name"),
                      parent_id: data.get("parent"),
                      sort_order: Number(data.get("order")),
                    },
                  },
                );
                setCreatingDepartment(false);
              })
            }
          >
            <label>
              部门名称
              <input
                className={field}
                name="name"
                defaultValue={department?.name}
                required
                maxLength={160}
              />
            </label>
            <label>
              上级部门
              <select
                className={field}
                name="parent"
                defaultValue={department?.parent_id || ""}
              >
                <option value="">根部门</option>
                {departments.data
                  ?.filter((d) => d.id !== department?.id)
                  .map((d) => (
                    <option key={d.id} value={d.id}>
                      {d.name}
                    </option>
                  ))}
              </select>
            </label>
            <label>
              排序
              <input
                className={field + " w-24"}
                name="order"
                type="number"
                defaultValue={department?.sort_order || 0}
              />
            </label>
            <Button disabled={busy}>保存部门</Button>
            <Button
              type="button"
              variant="outline"
              onClick={() => setCreatingDepartment(false)}
            >
              取消
            </Button>
          </form>
        )}
      </section>
      {admin && (
        <section id="organization-invitations" className="scroll-mt-24">
          <h2 className="text-lg font-semibold">邀请</h2>
          {invitations.error && (
            <p role="alert">{message(invitations.error)}</p>
          )}
          <form
            className="flex flex-wrap gap-3"
            onSubmit={(e) =>
              form(e, async (data) => {
                await api(root + "/invitations", {
                  method: "POST",
                  body: { email: data.get("email"), role: data.get("role") },
                });
              })
            }
          >
            <label>
              受邀邮箱
              <input
                className={field}
                type="email"
                name="email"
                required
                maxLength={254}
              />
            </label>
            <label>
              受邀角色
              <select className={field} name="role">
                <option value="member">成员</option>
                <option value="admin">管理员</option>
              </select>
            </label>
            <Button disabled={busy}>发送邀请</Button>
          </form>
          <ul>
            {invitations.data?.map((invitation) => (
              <li
                key={invitation.id}
                className="flex flex-wrap items-center justify-between py-2"
              >
                <span>
                  {invitation.email} · {invitation.role} · 到期{" "}
                  {new Date(invitation.expires_at * 1000).toLocaleString()}
                </span>
                <Button
                  variant="outline"
                  disabled={busy}
                  onClick={() =>
                    void run(async () => {
                      await api(`${root}/invitations/${invitation.id}`, {
                        method: "DELETE",
                      });
                    })
                  }
                >
                  撤销邀请
                </Button>
              </li>
            ))}
          </ul>
        </section>
      )}
      {organization.role === "owner" && (
        <section
          id="organization-ownership"
          className="scroll-mt-24 border-destructive/20"
        >
          <h2 className="text-lg font-semibold">转移所有权</h2>
          <p>
            仅转给当前页中已启用的人类成员；新密码验证后执行，原所有者降为管理员。
          </p>
          <form
            className="flex flex-wrap gap-3"
            onSubmit={(e) => {
              const target = e.currentTarget;
              form(e, async (data) => {
                if (!window.confirm("确认转移组织所有权？")) return;
                await api("/auth/reauthenticate", {
                  method: "POST",
                  body: { password: data.get("password") },
                });
                target.reset();
                await api(root + "/ownership/transfer", {
                  method: "POST",
                  body: { membership_id: data.get("member") },
                });
              });
            }}
          >
            <label>
              新所有者
              <select className={field} required name="member">
                <option value="">选择成员</option>
                {members.data?.items
                  .filter((m) => m.status === "active" && m.role !== "owner")
                  .map((m) => (
                    <option key={m.id} value={m.id}>
                      {m.display_name || m.email}
                    </option>
                  ))}
              </select>
            </label>
            <label>
              当前密码
              <input
                className={field}
                name="password"
                type="password"
                autoComplete="current-password"
                required
              />
            </label>
            <Button disabled={busy} variant="destructive">
              转移所有权
            </Button>
          </form>
        </section>
      )}
    </section>
  );
}
