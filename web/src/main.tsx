import React from "react";
import { createRoot } from "react-dom/client";
import { Caller, createWire, RPC } from "@ezenki/deploy-commander-installer-interface";
import type { Wire } from "@ezenki/deploy-commander-installer-interface";
import type { CommanderConnectionApproval } from "@ezenki/deploy-commander-connection-block-react";
import "@ezenki/deploy-commander-connection-block-react/styles.css";
import "./styles.css";
import { filterRegistrations } from "./domain-filters";
import { approvalActions, approvalViewState, connectionLabel, displayManagerName, isCurrentRequest, loadRegistrationPage } from "./approval-view";
import { CommanderConnection, loadCommanderApproval } from "../../shared/CommanderConnection";
import { DeploymentManager } from "../../shared/DeploymentManager";

type ManagerTokenManager = Awaited<ReturnType<typeof Caller.generateTokenManager>>;

function App({ wire, tokenManager }: { wire: Wire; tokenManager?: ManagerTokenManager }) {
  const [approval, setApproval] = React.useState<CommanderConnectionApproval>();
  const [domains, setDomains] = React.useState<any[]>([]);
  const [managerNames, setManagerNames] = React.useState<Record<string,string>>({});
  const [manager, setManager] = React.useState("");
  const [domain, setDomain] = React.useState("");
  const [status, setStatus] = React.useState("");
  const [filter, setFilter] = React.useState("");
  const [domainFilter, setDomainFilter] = React.useState("");
  const [statusFilter, setStatusFilter] = React.useState("");
  const [page, setPage] = React.useState(0);
  const [busyKey, setBusyKey] = React.useState("");
  const [loading, setLoading] = React.useState(false);
  const requestNumber = React.useRef(0);
  const caller = React.useMemo(() => RPC.SetupRPCCaller(wire), [wire]);
  React.useEffect(() => { let alive=true; void caller.getManager().then(async id=>{if(!alive)return;setManager(id);try{const saved=await loadCommanderApproval(wire,id);if(alive&&saved)setApproval(saved)}catch{/* Keep the connection block available if the saved approval cannot be read. */}}).catch(() => setStatus("Open HTTP Sender inside Deploy Commander.")); return()=>{alive=false}; }, [caller,wire]);
  const token = React.useCallback(async () => {if(!tokenManager)throw new Error("Manager token is not ready.");return tokenManager.getToken()}, [tokenManager]);
  const reload = React.useCallback(async () => {
    const current = ++requestNumber.current;
    setLoading(true);
    try { const t = await token(); const params = new URLSearchParams({ limit:"50", offset:String(page*50) }); if(filter.trim())params.set("manager",filter.trim()); if(domainFilter.trim())params.set("domain",domainFilter.trim()); if(statusFilter)params.set("status",statusFilter); const data = await loadRegistrationPage(fetch, `/admin/domains?${params}`, t); if(isCurrentRequest(current,requestNumber.current)){setDomains(data.items);setStatus("")} }
    catch { if(isCurrentRequest(current,requestNumber.current))setStatus("Could not load registrations. Check the Commander connection and administrator access, then retry."); }
    finally { if(isCurrentRequest(current,requestNumber.current))setLoading(false); }
  }, [token, page, filter, domainFilter, statusFilter]);
  React.useEffect(() => { if (manager && tokenManager) void reload(); }, [manager, tokenManager, reload]);
  React.useEffect(() => { if (!manager) return; let alive=true; void (async()=>{try{const names:Record<string,string>={};let offset=0;let total=Infinity;while(offset<total){const page=await caller.getManagers({limit:200,offset});if(page.offset!==offset||!Number.isSafeInteger(page.count)||page.count<0)throw new Error("invalid manager page");for(const entry of page.items)if(typeof entry.id==="string"&&typeof entry.name==="string")names[entry.id]=entry.name;total=page.count;offset+=page.items.length;if(page.items.length===0&&offset<total)throw new Error("incomplete manager catalog")}if(alive)setManagerNames(names)}catch{/* UUIDs remain visible if the manager catalog is not available. */}})();return()=>{alive=false}},[caller,manager]);
  async function transition(row: any, to: string) {
    const key = `${row.manager_id}:${row.domain}`; setBusyKey(key);
    try { const t = await token(); const response = await fetch("/admin/domains", { method: "POST", headers: { Authorization: `Bearer ${t}`, "Content-Type": "application/json" }, body: JSON.stringify({ manager_id: row.manager_id, domain: row.domain, from: row.status, to }) });
      if (!response.ok) { setStatus("This request changed or your session cannot approve it. Refresh the list and try again."); return; } await reload();
    } catch { setStatus("Could not update this registration. Check your administrator session and retry."); }
    finally { setBusyKey(""); }
  }
  const shown = filterRegistrations(domains, filter, domainFilter, statusFilter);
  const viewState = approvalViewState(loading, status.startsWith("Could not load registrations."), shown.length);
  return <main className="mx-auto max-w-6xl p-6 md:p-10"><header className="mb-8 flex flex-wrap items-end justify-between gap-4"><div><p className="text-sm font-semibold uppercase tracking-widest text-indigo-700">Deploy Commander extension</p><h1 className="mt-2 text-3xl font-bold">HTTP Sender</h1><p className="mt-2 text-slate-600">Review domains requested by connected managers.</p></div><span className="rounded-full bg-white px-4 py-2 text-sm shadow">{connectionLabel(manager)}</span></header>
    {!approval && <section className="mb-8 rounded-2xl bg-white p-5 shadow-sm"><h2 className="mb-3 text-lg font-semibold">Commander connection</h2><CommanderConnection wire={wire} managerId={manager} onApproved={setApproval}/></section>}
    {approval && <p className="mb-4 rounded-xl bg-emerald-50 p-4 text-emerald-800">Commander connection approved.</p>}
    {status && <p role="status" className="mb-4 rounded-xl bg-amber-50 p-4 text-amber-900">{status}</p>}
    <section className="rounded-2xl bg-white p-5 shadow-sm"><div className="mb-5 flex flex-wrap items-center justify-between gap-3"><div><h2 className="text-xl font-semibold">Domain registrations</h2><p className="text-sm text-slate-500">Approval applies to the exact hostname across all protocols and ports.</p></div><button className="rounded-lg border px-4 py-2" onClick={()=>void reload()}>Refresh</button></div>
      <div className="mb-5 flex flex-wrap gap-3"><label className="block"><span className="mb-1 block text-sm font-medium">Manager ID</span><input className="w-full rounded-lg border px-3 py-2 md:w-72" value={filter} onChange={e=>{setFilter(e.target.value);setPage(0)}} placeholder="Filter by manager"/></label><label className="block"><span className="mb-1 block text-sm font-medium">Domain</span><input className="w-full rounded-lg border px-3 py-2 md:w-72" value={domainFilter} onChange={e=>{setDomainFilter(e.target.value);setPage(0)}} placeholder="Filter by domain"/></label><label className="block"><span className="mb-1 block text-sm font-medium">Status</span><select className="rounded-lg border bg-white px-3 py-2" value={statusFilter} onChange={e=>{setStatusFilter(e.target.value);setPage(0)}}><option value="">All statuses</option><option value="pending">Pending</option><option value="approved">Approved</option><option value="denied">Denied</option></select></label></div>
      <div className="overflow-x-auto"><table className="w-full text-left text-sm"><thead><tr className="border-b text-slate-500"><th className="p-3">Manager</th><th className="p-3">Domain</th><th className="p-3">Status</th><th className="p-3">Action</th></tr></thead><tbody>{shown.map(row=><tr className="border-b last:border-0" key={`${row.manager_id}:${row.domain}`}><td className="p-3"><span>{displayManagerName(managerNames,row.manager_id)}</span><span className="mt-1 block font-mono text-xs text-slate-500">{row.manager_id}</span></td><td className="p-3 font-medium">{row.domain}</td><td className="p-3 capitalize">{row.status}</td><td className="flex gap-2 p-3">{approvalActions(row.status).map(action=><button key={action.to} disabled={!approval||busyKey!==""} className={`${action.to==="approved"?"rounded-md bg-indigo-700 text-white":"rounded-md border"} px-3 py-1.5 disabled:opacity-50 focus-visible:outline focus-visible:outline-2`} onClick={()=>void transition(row,action.to)}>{action.label}</button>)}</td></tr>)}</tbody></table>{viewState==="loading"&&<p role="status" className="p-8 text-center text-slate-500">Loading registrations…</p>}{viewState==="empty"&&<p className="p-8 text-center text-slate-500">No matching registrations.</p>}</div>
      <nav aria-label="Domain registration pages" className="mt-4 flex items-center justify-between"><button className="rounded-md border px-3 py-2 disabled:opacity-40" disabled={page===0} onClick={()=>setPage(current=>Math.max(0,current-1))}>Previous</button><span className="text-sm text-slate-500">Page {page+1}</span><button className="rounded-md border px-3 py-2 disabled:opacity-40" disabled={domains.length<50} onClick={()=>setPage(current=>current+1)}>Next</button></nav>
    </section><section className="mt-8 rounded-2xl bg-white p-5 shadow-sm"><h2 className="mb-3 text-xl font-semibold">Sender deployment</h2><DeploymentManager wire={wire} managerId={manager} approval={approval}/></section></main>;
}

function MountedManager(){
  const [wire]=React.useState(()=>createWire(async () => ({ok:false,error:{message:"Unsupported interface call"}})));
  const [tokenManager,setTokenManager]=React.useState<ManagerTokenManager>();
  React.useEffect(()=>{let active=true;let tokens:ManagerTokenManager|undefined;const caller=RPC.SetupRPCCaller(wire);void Caller.generateTokenManager(caller).then(created=>{tokens=created;if(active)setTokenManager(created);else created.dispose()}).catch(()=>undefined);return()=>{active=false;tokens?.dispose()}},[wire]);
  React.useEffect(()=>()=>wire.end(),[wire]);
  return <App wire={wire} tokenManager={tokenManager}/>;
}
createRoot(document.getElementById("root")!).render(<MountedManager/>);
