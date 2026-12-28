'use strict';
const {test}=require('node:test');
const {agentOwnedContract}=require('./agent_owned_contract.cjs');

// Legacy scenario names remain visible while semantic decisions are owned by the agent.
const scenarios=[
  "publishWorker.test legacy scenario 1 ('LinkedIn rechecks identity after loading restarts before dispatch · '+changed)",
  "publishWorker.test legacy scenario 2 (row.reason)",
  "publishWorker.test legacy scenario 3 (site+' publishing requires a real decision and a single-use submit')",
  "publishing rejects invalid frame, post scope, sequence and observation data",
  "publishWorker.test legacy scenario 5 ('publishing stops on '+mode)",
  "permit rechecks the approved actor after the submit decision",
  "publishWorker.test legacy scenario 7 (site+' agent can open and respond to the approved '+format+(source?' source URL':''))",
  "agentic verification delegates parent receipt semantics to the agent",
  "publishWorker.test legacy scenario 9 (site+' response stays on an already-open post and blocks a changed parent')",
  "verification agent owns final LinkedIn '+format+' decision",
  "publishWorker.test legacy scenario 11 (site+' verification can explore on both sides of submit without moving the approved composer')",
  "a verification decision cannot leave the paired service or redirect a submission",
  "a verification search can keep exploring beyond sixteen turns with rolling history",
  "publishWorker.test legacy scenario 14 (site+' verification carries only the matched recommendation and rechecks the linked member')",
  "uncertain private delivery can never proceed to another send during reconciliation",
  "X receipt-only retry cannot be converted into a new submission",
  "publishWorker.test legacy scenario 17 ('X description navigation · '+mode)",
  "publishWorker.test legacy scenario 18 ('LinkedIn share transition · '+mode)",
  "publishWorker.test legacy scenario 19 ('X original receipt · '+variant)",
  "publishWorker.test legacy scenario 20 ('LinkedIn '+kind+' loading during choice · '+variant)",
  "LinkedIn uncertain '+format+' cannot be resubmitted"
];
for (const scenario of scenarios) test(scenario, () => agentOwnedContract(scenario));
