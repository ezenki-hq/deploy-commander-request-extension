import React from "react";
import { createRoot } from "react-dom/client";
import { createWire, RPC } from "@ezenki/deploy-commander-installer-interface";
import type { Wire } from "@ezenki/deploy-commander-installer-interface";
import type { CommanderConnectionApproval } from "@ezenki/deploy-commander-connection-block-react";
import "@ezenki/deploy-commander-connection-block-react/styles.css";
import "../../web/src/styles.css";
import { RUNNER_IMAGE } from "../../shared/deployment";
import { CommanderConnection, loadCommanderApproval } from "../../shared/CommanderConnection";
import { DeploymentManager } from "../../shared/DeploymentManager";
function App({wire}:{wire:Wire}) {
  const caller=React.useMemo(()=>RPC.SetupRPCCaller(wire),[wire]);
  const [manager,setManager]=React.useState("");const [approval,setApproval]=React.useState<CommanderConnectionApproval>();
  React.useEffect(()=>{let alive=true;void caller.getManager().then(async id=>{if(!alive)return;setManager(id);try{const saved=await loadCommanderApproval(wire,id);if(alive&&saved)setApproval(saved)}catch{/* Keep the connection block available if the saved approval cannot be read. */}}).catch(()=>undefined);return()=>{alive=false}},[caller,wire]);
  return <main className="mx-auto max-w-3xl p-6 md:p-10"><p className="text-sm font-bold uppercase tracking-widest text-indigo-700">Deploy Commander</p><h1 className="mt-2 text-3xl font-bold">Install HTTP Sender</h1><p className="mt-3 text-slate-600">Connect Commander, then deploy the sender extension with the standard runner ({RUNNER_IMAGE}).</p>{!approval&&<section className="my-8 rounded-2xl bg-white p-5 shadow"><h2 className="mb-3 text-lg font-semibold">Commander connection</h2><CommanderConnection wire={wire} managerId={manager} onApproved={setApproval}/></section>}<DeploymentManager wire={wire} managerId={manager} approval={approval}/></main>
}
function MountedInstaller(){
  const [wire]=React.useState(()=>createWire(async()=>({ok:false,error:{message:"Unsupported interface call"}}),event=>window.dispatchEvent(new CustomEvent("dc-run-update",{detail:event}))));
  React.useEffect(()=>()=>wire.end(),[wire]);
  return <App wire={wire}/>;
}
createRoot(document.getElementById("root")!).render(<MountedInstaller/>);
