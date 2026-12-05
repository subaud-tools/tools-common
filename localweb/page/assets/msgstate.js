// Generated from tools-common/msgstate; do not edit. Regenerate with
// go test ./localweb/page -run TestMessageStatesFile -update
export const MESSAGE_STATES = [{"state":"sent","label":"sent"},{"state":"with_agent","label":"with the agent"},{"state":"working","label":"working"},{"state":"answered","label":"answered"},{"state":"declined","label":"declined"},{"state":"failed","label":"failed"},{"state":"no_reply","label":"no reply"}];
// The states in which a note holds its thing with the agent (msgstate's Holds).
export const HOLDING_STATES = ["sent","with_agent","working"];
export const holds = s => HOLDING_STATES.includes(s);
