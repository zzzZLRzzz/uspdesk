package mockagent

import (
	"fmt"
	"sort"
	"strconv"
	"strings"
	"sync"

	"uspdesk/internal/usp/pb"
	"uspdesk/internal/usp/value"
)

type paramDef struct {
	name     string
	typ      pb.GetSupportedDMResp_ParamValueType
	writable bool
}

type cmdDef struct {
	name    string
	inputs  []string
	outputs []string
	async   bool
}

type eventDef struct {
	name string
	args []string
}

type objDef struct {
	path       string
	access     pb.GetSupportedDMResp_ObjAccessType
	multi      bool
	params     []paramDef
	commands   []cmdDef
	events     []eventDef
	uniqueKeys []string
}

// Model is a small in-memory TR-181-like data model used by the built-in mock Agent.
type Model struct {
	mu        sync.Mutex
	defs      []*objDef
	defByPath map[string]*objDef
	vals      map[string]map[string]string
}

func newModel() *Model {
	m := &Model{defByPath: map[string]*objDef{}, vals: map[string]map[string]string{}}
	add := func(d *objDef) {
		m.defs = append(m.defs, d)
		m.defByPath[d.path] = d
	}
	add(&objDef{path: "Device.", access: pb.GetSupportedDMResp_OBJ_READ_ONLY})
	add(&objDef{
		path: "Device.DeviceInfo.", access: pb.GetSupportedDMResp_OBJ_READ_ONLY,
		params: []paramDef{
			{name: "Manufacturer", typ: pb.GetSupportedDMResp_PARAM_STRING},
			{name: "ModelName", typ: pb.GetSupportedDMResp_PARAM_STRING},
			{name: "SoftwareVersion", typ: pb.GetSupportedDMResp_PARAM_STRING},
			{name: "SerialNumber", typ: pb.GetSupportedDMResp_PARAM_STRING},
			{name: "UpTime", typ: pb.GetSupportedDMResp_PARAM_UNSIGNED_INT},
		},
	})
	add(&objDef{path: "Device.WiFi.", access: pb.GetSupportedDMResp_OBJ_READ_ONLY})
	add(&objDef{
		path: "Device.WiFi.Radio.", access: pb.GetSupportedDMResp_OBJ_READ_ONLY, multi: true,
		params: []paramDef{
			{name: "Enable", typ: pb.GetSupportedDMResp_PARAM_BOOLEAN, writable: true},
			{name: "Channel", typ: pb.GetSupportedDMResp_PARAM_UNSIGNED_INT, writable: true},
			{name: "OperatingFrequencyBand", typ: pb.GetSupportedDMResp_PARAM_STRING},
			{name: "Status", typ: pb.GetSupportedDMResp_PARAM_STRING},
		},
		commands: []cmdDef{
			{name: "Reset()"},
			{name: "GetStatistics()", outputs: []string{"BytesSent", "BytesReceived"}},
		},
		events: []eventDef{{name: "ChannelChange!", args: []string{"Channel"}}},
	})
	add(&objDef{
		path: "Device.WiFi.SSID.", access: pb.GetSupportedDMResp_OBJ_ADD_DELETE, multi: true,
		params: []paramDef{
			{name: "Name", typ: pb.GetSupportedDMResp_PARAM_STRING, writable: true},
			{name: "SSID", typ: pb.GetSupportedDMResp_PARAM_STRING, writable: true},
			{name: "Enable", typ: pb.GetSupportedDMResp_PARAM_BOOLEAN, writable: true},
			{name: "BSSID", typ: pb.GetSupportedDMResp_PARAM_STRING},
		},
		uniqueKeys: []string{"Name"},
	})
	add(&objDef{path: "Device.IP.", access: pb.GetSupportedDMResp_OBJ_READ_ONLY})
	add(&objDef{
		path: "Device.IP.Interface.", access: pb.GetSupportedDMResp_OBJ_READ_ONLY, multi: true,
		params: []paramDef{
			{name: "Name", typ: pb.GetSupportedDMResp_PARAM_STRING},
			{name: "Enable", typ: pb.GetSupportedDMResp_PARAM_BOOLEAN, writable: true},
			{name: "IPv4Address", typ: pb.GetSupportedDMResp_PARAM_STRING},
		},
		uniqueKeys: []string{"Name"},
	})

	m.vals["Device."] = map[string]string{}
	m.vals["Device.DeviceInfo."] = map[string]string{
		"Manufacturer": "MockCorp", "ModelName": "USP-MOCK-1000", "SoftwareVersion": "1.0.0",
		"SerialNumber": "MOCK0001", "UpTime": "86400",
	}
	m.vals["Device.WiFi."] = map[string]string{}
	m.vals["Device.WiFi.Radio.1."] = map[string]string{
		"Enable": "true", "Channel": "36", "OperatingFrequencyBand": "5GHz", "Status": "Up",
	}
	m.vals["Device.WiFi.Radio.2."] = map[string]string{
		"Enable": "true", "Channel": "6", "OperatingFrequencyBand": "2.4GHz", "Status": "Up",
	}
	m.vals["Device.WiFi.SSID.1."] = map[string]string{
		"Name": "Primary", "SSID": "Mock-WiFi", "Enable": "true", "BSSID": "00:11:22:33:44:55",
	}
	m.vals["Device.WiFi.SSID.2."] = map[string]string{
		"Name": "Guest", "SSID": "Mock-Guest", "Enable": "false", "BSSID": "00:11:22:33:44:66",
	}
	m.vals["Device.IP."] = map[string]string{}
	m.vals["Device.IP.Interface.1."] = map[string]string{
		"Name": "wan", "Enable": "true", "IPv4Address": "192.168.1.10",
	}
	return m
}

// HandleRequest processes a usp.Msg Request and returns a Response/Error message.
// It returns nil when no response must be sent (Operate with send_resp=false).
func (m *Model) HandleRequest(req *pb.Msg) *pb.Msg {
	if req == nil || req.Body == nil {
		return errMsg(req, 7000, "invalid request")
	}
	rt, ok := req.Body.MsgBody.(*pb.Body_Request)
	if !ok || rt.Request == nil {
		return errMsg(req, 7000, "message body is not a request")
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	switch rq := rt.Request.ReqType.(type) {
	case *pb.Request_Get:
		return m.handleGet(req, rq.Get)
	case *pb.Request_GetSupportedDm:
		return m.handleGetSupportedDM(req, rq.GetSupportedDm)
	case *pb.Request_GetInstances:
		return m.handleGetInstances(req, rq.GetInstances)
	case *pb.Request_GetSupportedProtocol:
		return m.handleGetSupportedProtocol(req, rq.GetSupportedProtocol)
	case *pb.Request_Set:
		return m.handleSet(req, rq.Set)
	case *pb.Request_Add:
		return m.handleAdd(req, rq.Add)
	case *pb.Request_Delete:
		return m.handleDelete(req, rq.Delete)
	case *pb.Request_Operate:
		return m.handleOperate(req, rq.Operate)
	default:
		return errMsg(req, 7001, "unsupported request type")
	}
}

func msgID(req *pb.Msg) string {
	if req != nil && req.Header != nil {
		return req.Header.MsgId
	}
	return ""
}

func okResp(req *pb.Msg, mt pb.Header_MsgType, resp *pb.Response) *pb.Msg {
	return &pb.Msg{
		Header: &pb.Header{MsgId: msgID(req), MsgType: mt},
		Body:   &pb.Body{MsgBody: &pb.Body_Response{Response: resp}},
	}
}

func errMsg(req *pb.Msg, code uint32, text string) *pb.Msg {
	return &pb.Msg{
		Header: &pb.Header{MsgId: msgID(req), MsgType: pb.Header_ERROR},
		Body: &pb.Body{MsgBody: &pb.Body_Error{Error: &pb.Error{
			ErrCode: code, ErrMsg: text,
		}}},
	}
}

func copyMap(in map[string]string) map[string]string {
	out := make(map[string]string, len(in))
	for k, v := range in {
		out[k] = v
	}
	return out
}

func isDigits(s string) bool {
	if s == "" {
		return false
	}
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}

func findParamDef(d *objDef, name string) *paramDef {
	for i := range d.params {
		if d.params[i].name == name {
			return &d.params[i]
		}
	}
	return nil
}

func findCmdDef(d *objDef, name string) *cmdDef {
	for i := range d.commands {
		if d.commands[i].name == name {
			return &d.commands[i]
		}
	}
	return nil
}

func (m *Model) defOfInstancePath(path string) *objDef {
	for _, d := range m.defs {
		if d.multi {
			if !strings.HasPrefix(path, d.path) {
				continue
			}
			rest := strings.TrimPrefix(path, d.path)
			rest = strings.TrimSuffix(rest, ".")
			if isDigits(rest) {
				return d
			}
			continue
		}
		if path == d.path {
			return d
		}
	}
	return nil
}

func (m *Model) instancePathsForDef(d *objDef) []string {
	var paths []string
	for path := range m.vals {
		if m.defOfInstancePath(path) == d {
			paths = append(paths, path)
		}
	}
	sort.Slice(paths, func(i, j int) bool {
		return instanceNumber(d, paths[i]) < instanceNumber(d, paths[j])
	})
	return paths
}

func instanceNumber(d *objDef, path string) int {
	rest := strings.TrimSuffix(strings.TrimPrefix(path, d.path), ".")
	n, _ := strconv.Atoi(rest)
	return n
}

func (m *Model) nextInstanceNumber(d *objDef) int {
	max := 0
	for _, path := range m.instancePathsForDef(d) {
		if n := instanceNumber(d, path); n > max {
			max = n
		}
	}
	return max + 1
}

// findInstanceForParam finds an instance path prefix and direct parameter name for a full parameter path.
func (m *Model) findInstanceForParam(fullPath string) (instPath, param string, ok bool) {
	best := ""
	for path := range m.vals {
		if strings.HasPrefix(fullPath, path) && len(path) > len(best) {
			best = path
		}
	}
	if best == "" {
		return "", "", false
	}
	rest := strings.TrimPrefix(fullPath, best)
	if rest == "" || strings.Contains(rest, ".") {
		return "", "", false
	}
	return best, rest, true
}

func (m *Model) handleGet(req *pb.Msg, g *pb.Get) *pb.Msg {
	resp := &pb.GetResp{}
	for _, p := range g.ParamPaths {
		rr := &pb.GetResp_RequestedPathResult{RequestedPath: p}
		results, code, em := m.getResolved(p)
		if code != 0 {
			rr.ErrCode = code
			rr.ErrMsg = em
		} else {
			rr.ResolvedPathResults = results
		}
		resp.ReqPathResults = append(resp.ReqPathResults, rr)
	}
	return okResp(req, pb.Header_GET_RESP, &pb.Response{RespType: &pb.Response_GetResp{GetResp: resp}})
}

func (m *Model) getResolved(path string) ([]*pb.GetResp_ResolvedPathResult, uint32, string) {
	if strings.Contains(path, "*") {
		return m.getWildcard(path), 0, ""
	}
	if strings.HasSuffix(path, ".") {
		if vals, ok := m.vals[path]; ok {
			return []*pb.GetResp_ResolvedPathResult{{ResolvedPath: path, ResultParams: copyMap(vals)}}, 0, ""
		}
		if d := m.defByPath[path]; d != nil && d.multi {
			var out []*pb.GetResp_ResolvedPathResult
			for _, ip := range m.instancePathsForDef(d) {
				out = append(out, &pb.GetResp_ResolvedPathResult{ResolvedPath: ip, ResultParams: copyMap(m.vals[ip])})
			}
			return out, 0, ""
		}
		return nil, 7026, "path not found in supported data model"
	}
	inst, param, ok := m.findInstanceForParam(path)
	if !ok {
		return nil, 7026, "path not found in supported data model"
	}
	d := m.defOfInstancePath(inst)
	if d == nil || findParamDef(d, param) == nil {
		return nil, 7026, "path not found in supported data model"
	}
	vals, ok := m.vals[inst]
	if !ok {
		return nil, 7026, "path not found in supported data model"
	}
	return []*pb.GetResp_ResolvedPathResult{{ResolvedPath: inst, ResultParams: map[string]string{param: vals[param]}}}, 0, ""
}

func (m *Model) getWildcard(pattern string) []*pb.GetResp_ResolvedPathResult {
	groups := map[string]map[string]string{}
	for inst, vals := range m.vals {
		if wildcardMatch(pattern, inst) {
			if groups[inst] == nil {
				groups[inst] = map[string]string{}
			}
			for k, v := range vals {
				groups[inst][k] = v
			}
			continue
		}
		for k, v := range vals {
			if wildcardMatch(pattern, inst+k) {
				if groups[inst] == nil {
					groups[inst] = map[string]string{}
				}
				groups[inst][k] = v
			}
		}
	}
	keys := make([]string, 0, len(groups))
	for k := range groups {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	out := make([]*pb.GetResp_ResolvedPathResult, 0, len(keys))
	for _, k := range keys {
		out = append(out, &pb.GetResp_ResolvedPathResult{ResolvedPath: k, ResultParams: groups[k]})
	}
	return out
}

// wildcardMatch matches pattern where '*' matches any sequence of characters.
func wildcardMatch(pattern, s string) bool {
	pi, si := 0, 0
	star, match := -1, 0
	for si < len(s) {
		if pi < len(pattern) && (pattern[pi] == s[si]) {
			pi++
			si++
		} else if pi < len(pattern) && pattern[pi] == '*' {
			star = pi
			match = si
			pi++
		} else if star != -1 {
			pi = star + 1
			match++
			si = match
		} else {
			return false
		}
	}
	for pi < len(pattern) && pattern[pi] == '*' {
		pi++
	}
	return pi == len(pattern)
}

func (m *Model) handleGetSupportedDM(req *pb.Msg, g *pb.GetSupportedDM) *pb.Msg {
	resp := &pb.GetSupportedDMResp{}
	for _, p := range g.ObjPaths {
		rr := &pb.GetSupportedDMResp_RequestedObjectResult{ReqObjPath: p}
		d := m.defByPath[p]
		if d == nil {
			rr.ErrCode = 7026
			rr.ErrMsg = "object not found in supported data model"
		} else {
			defs := []*objDef{d}
			if !g.FirstLevelOnly {
				for _, cand := range m.defs {
					if cand != d && strings.HasPrefix(cand.path, d.path) {
						defs = append(defs, cand)
					}
				}
			}
			for _, od := range defs {
				rr.SupportedObjs = append(rr.SupportedObjs, m.supportedObj(od, g))
			}
		}
		resp.ReqObjResults = append(resp.ReqObjResults, rr)
	}
	return okResp(req, pb.Header_GET_SUPPORTED_DM_RESP, &pb.Response{RespType: &pb.Response_GetSupportedDmResp{GetSupportedDmResp: resp}})
}

func (m *Model) supportedObj(d *objDef, g *pb.GetSupportedDM) *pb.GetSupportedDMResp_SupportedObjectResult {
	so := &pb.GetSupportedDMResp_SupportedObjectResult{
		SupportedObjPath: d.path,
		Access:           d.access,
		IsMultiInstance:  d.multi,
	}
	if g.ReturnParams {
		for _, p := range d.params {
			access := pb.GetSupportedDMResp_PARAM_READ_ONLY
			if p.writable {
				access = pb.GetSupportedDMResp_PARAM_READ_WRITE
			}
			so.SupportedParams = append(so.SupportedParams, &pb.GetSupportedDMResp_SupportedParamResult{
				ParamName:   p.name,
				Access:      access,
				ValueType:   p.typ,
				ValueChange: pb.GetSupportedDMResp_VALUE_CHANGE_ALLOWED,
			})
		}
	}
	if g.ReturnCommands {
		for _, c := range d.commands {
			ct := pb.GetSupportedDMResp_CMD_SYNC
			if c.async {
				ct = pb.GetSupportedDMResp_CMD_ASYNC
			}
			so.SupportedCommands = append(so.SupportedCommands, &pb.GetSupportedDMResp_SupportedCommandResult{
				CommandName:    c.name,
				InputArgNames:  c.inputs,
				OutputArgNames: c.outputs,
				CommandType:    ct,
			})
		}
	}
	if g.ReturnEvents {
		for _, e := range d.events {
			so.SupportedEvents = append(so.SupportedEvents, &pb.GetSupportedDMResp_SupportedEventResult{
				EventName: e.name,
				ArgNames:  e.args,
			})
		}
	}
	if g.ReturnUniqueKeySets && len(d.uniqueKeys) > 0 {
		so.UniqueKeySets = append(so.UniqueKeySets, &pb.GetSupportedDMResp_SupportedUniqueKeySet{KeyNames: d.uniqueKeys})
	}
	return so
}

func (m *Model) handleGetInstances(req *pb.Msg, g *pb.GetInstances) *pb.Msg {
	resp := &pb.GetInstancesResp{}
	for _, p := range g.ObjPaths {
		rr := &pb.GetInstancesResp_RequestedPathResult{RequestedPath: p}
		d := m.defByPath[p]
		if d == nil {
			rr.ErrCode = 7026
			rr.ErrMsg = "path not found in supported data model"
		} else if !d.multi {
			rr.ErrCode = 7018
			rr.ErrMsg = "object is not a table"
		} else {
			for _, ip := range m.instancePathsForDef(d) {
				uk := map[string]string{}
				for _, k := range d.uniqueKeys {
					uk[k] = m.vals[ip][k]
				}
				rr.CurrInsts = append(rr.CurrInsts, &pb.GetInstancesResp_CurrInstance{
					InstantiatedObjPath: ip,
					UniqueKeys:          uk,
				})
			}
		}
		resp.ReqPathResults = append(resp.ReqPathResults, rr)
	}
	return okResp(req, pb.Header_GET_INSTANCES_RESP, &pb.Response{RespType: &pb.Response_GetInstancesResp{GetInstancesResp: resp}})
}

func (m *Model) handleGetSupportedProtocol(req *pb.Msg, _ *pb.GetSupportedProtocol) *pb.Msg {
	return okResp(req, pb.Header_GET_SUPPORTED_PROTO_RESP, &pb.Response{
		RespType: &pb.Response_GetSupportedProtocolResp{GetSupportedProtocolResp: &pb.GetSupportedProtocolResp{
			AgentSupportedProtocolVersions: "1.5",
		}},
	})
}

func (m *Model) validateParam(d *objDef, param, raw string) (normalized string, code uint32, msg string) {
	pd := findParamDef(d, param)
	if pd == nil {
		return "", 7010, "unknown parameter"
	}
	if !pd.writable {
		return "", 7013, "parameter is not writable"
	}
	switch pd.typ {
	case pb.GetSupportedDMResp_PARAM_BOOLEAN:
		b, err := value.ParseBool(raw)
		if err != nil {
			return "", 7012, err.Error()
		}
		return value.FormatBool(b), 0, ""
	case pb.GetSupportedDMResp_PARAM_UNSIGNED_INT, pb.GetSupportedDMResp_PARAM_UNSIGNED_LONG:
		n, err := value.ParseUint(raw)
		if err != nil || n > 4294967295 {
			return "", 7012, "invalid unsignedInt value"
		}
		if param == "Channel" && (n < 1 || n > 196) {
			return "", 7012, "Channel must be in range 1..196"
		}
		return strconv.FormatUint(n, 10), 0, ""
	case pb.GetSupportedDMResp_PARAM_INT, pb.GetSupportedDMResp_PARAM_LONG:
		n, err := value.ParseInt(raw)
		if err != nil {
			return "", 7012, err.Error()
		}
		return strconv.FormatInt(n, 10), 0, ""
	default:
		return raw, 0, ""
	}
}

func (m *Model) handleSet(req *pb.Msg, s *pb.Set) *pb.Msg {
	resp := &pb.SetResp{}
	anyFailed := false
	var allParamErrs []*pb.Error_ParamError
	for _, uo := range s.UpdateObjs {
		objRes := &pb.SetResp_UpdatedObjectResult{RequestedPath: uo.ObjPath}
		vals, exists := m.vals[uo.ObjPath]
		d := m.defOfInstancePath(uo.ObjPath)
		if !exists || d == nil {
			anyFailed = true
			objRes.OperStatus = &pb.SetResp_UpdatedObjectResult_OperationStatus{OperStatus: &pb.SetResp_UpdatedObjectResult_OperationStatus_OperFailure{
				OperFailure: &pb.SetResp_UpdatedObjectResult_OperationStatus_OperationFailure{ErrCode: 7026, ErrMsg: "object instance not found"},
			}}
			resp.UpdatedObjResults = append(resp.UpdatedObjResults, objRes)
			allParamErrs = append(allParamErrs, &pb.Error_ParamError{ParamPath: uo.ObjPath, ErrCode: 7026, ErrMsg: "object instance not found"})
			continue
		}
		type pendingSet struct{ name, val string }
		var pending []pendingSet
		var paramErrs []*pb.SetResp_ParameterError
		requiredFailed := false
		for _, ps := range uo.ParamSettings {
			norm, code, em := m.validateParam(d, ps.Param, ps.Value)
			if code != 0 {
				paramErrs = append(paramErrs, &pb.SetResp_ParameterError{Param: ps.Param, ErrCode: code, ErrMsg: em})
				if ps.Required {
					requiredFailed = true
					allParamErrs = append(allParamErrs, &pb.Error_ParamError{ParamPath: uo.ObjPath + ps.Param, ErrCode: code, ErrMsg: em})
				}
				continue
			}
			pending = append(pending, pendingSet{name: ps.Param, val: norm})
		}
		if requiredFailed {
			anyFailed = true
			objRes.OperStatus = &pb.SetResp_UpdatedObjectResult_OperationStatus{OperStatus: &pb.SetResp_UpdatedObjectResult_OperationStatus_OperFailure{
				OperFailure: &pb.SetResp_UpdatedObjectResult_OperationStatus_OperationFailure{
					ErrCode:             7021,
					ErrMsg:              "required parameter update failed",
					UpdatedInstFailures: []*pb.SetResp_UpdatedInstanceFailure{{AffectedPath: uo.ObjPath, ParamErrs: paramErrs}},
				},
			}}
			resp.UpdatedObjResults = append(resp.UpdatedObjResults, objRes)
			continue
		}
		updated := map[string]string{}
		for _, p := range pending {
			vals[p.name] = p.val
			updated[p.name] = p.val
		}
		objRes.OperStatus = &pb.SetResp_UpdatedObjectResult_OperationStatus{OperStatus: &pb.SetResp_UpdatedObjectResult_OperationStatus_OperSuccess{
			OperSuccess: &pb.SetResp_UpdatedObjectResult_OperationStatus_OperationSuccess{
				UpdatedInstResults: []*pb.SetResp_UpdatedInstanceResult{{
					AffectedPath: uo.ObjPath, ParamErrs: paramErrs, UpdatedParams: updated,
				}},
			},
		}}
		resp.UpdatedObjResults = append(resp.UpdatedObjResults, objRes)
	}
	if !s.AllowPartial && anyFailed {
		return &pb.Msg{
			Header: &pb.Header{MsgId: msgID(req), MsgType: pb.Header_ERROR},
			Body: &pb.Body{MsgBody: &pb.Body_Error{Error: &pb.Error{
				ErrCode: 7021, ErrMsg: "set failed (allow_partial=false)", ParamErrs: allParamErrs,
			}}},
		}
	}
	return okResp(req, pb.Header_SET_RESP, &pb.Response{RespType: &pb.Response_SetResp{SetResp: resp}})
}

func defaultParamValue(p paramDef) string {
	switch p.typ {
	case pb.GetSupportedDMResp_PARAM_BOOLEAN:
		return "false"
	case pb.GetSupportedDMResp_PARAM_UNSIGNED_INT, pb.GetSupportedDMResp_PARAM_UNSIGNED_LONG, pb.GetSupportedDMResp_PARAM_INT, pb.GetSupportedDMResp_PARAM_LONG:
		return "0"
	default:
		return ""
	}
}

func (m *Model) handleAdd(req *pb.Msg, a *pb.Add) *pb.Msg {
	resp := &pb.AddResp{}
	anyFailed := false
	var topErrs []*pb.Error_ParamError
	firstFailCode := uint32(7017)
	for _, co := range a.CreateObjs {
		objRes := &pb.AddResp_CreatedObjectResult{RequestedPath: co.ObjPath}
		d := m.defByPath[co.ObjPath]
		if d == nil || !d.multi || d.access == pb.GetSupportedDMResp_OBJ_READ_ONLY || d.access == pb.GetSupportedDMResp_OBJ_DELETE_ONLY {
			anyFailed = true
			objRes.OperStatus = &pb.AddResp_CreatedObjectResult_OperationStatus{OperStatus: &pb.AddResp_CreatedObjectResult_OperationStatus_OperFailure{
				OperFailure: &pb.AddResp_CreatedObjectResult_OperationStatus_OperationFailure{ErrCode: 7019, ErrMsg: "object is not creatable"},
			}}
			resp.CreatedObjResults = append(resp.CreatedObjResults, objRes)
			topErrs = append(topErrs, &pb.Error_ParamError{ParamPath: co.ObjPath, ErrCode: 7019, ErrMsg: "object is not creatable"})
			continue
		}
		newVals := map[string]string{}
		for _, p := range d.params {
			newVals[p.name] = defaultParamValue(p)
		}
		var paramErrs []*pb.AddResp_ParameterError
		requiredFailed := false
		for _, ps := range co.ParamSettings {
			norm, code, em := m.validateParam(d, ps.Param, ps.Value)
			if code != 0 {
				paramErrs = append(paramErrs, &pb.AddResp_ParameterError{Param: ps.Param, ErrCode: code, ErrMsg: em})
				if ps.Required {
					requiredFailed = true
					topErrs = append(topErrs, &pb.Error_ParamError{ParamPath: co.ObjPath + ps.Param, ErrCode: code, ErrMsg: em})
				}
				continue
			}
			newVals[ps.Param] = norm
		}
		if requiredFailed {
			anyFailed = true
			firstFailCode = 7021
			objRes.OperStatus = &pb.AddResp_CreatedObjectResult_OperationStatus{OperStatus: &pb.AddResp_CreatedObjectResult_OperationStatus_OperFailure{
				OperFailure: &pb.AddResp_CreatedObjectResult_OperationStatus_OperationFailure{ErrCode: 7021, ErrMsg: "required parameter failed"},
			}}
			resp.CreatedObjResults = append(resp.CreatedObjResults, objRes)
			continue
		}
		n := m.nextInstanceNumber(d)
		ip := fmt.Sprintf("%s%d.", d.path, n)
		for _, k := range d.uniqueKeys {
			if newVals[k] == "" {
				if k == "Name" {
					if v := newVals["SSID"]; v != "" {
						newVals[k] = v
					} else {
						newVals[k] = fmt.Sprintf("ssid-%d", n)
					}
				}
			}
		}
		m.vals[ip] = newVals
		uk := map[string]string{}
		for _, k := range d.uniqueKeys {
			uk[k] = newVals[k]
		}
		objRes.OperStatus = &pb.AddResp_CreatedObjectResult_OperationStatus{OperStatus: &pb.AddResp_CreatedObjectResult_OperationStatus_OperSuccess{
			OperSuccess: &pb.AddResp_CreatedObjectResult_OperationStatus_OperationSuccess{
				InstantiatedPath: ip, ParamErrs: paramErrs, UniqueKeys: uk,
			},
		}}
		resp.CreatedObjResults = append(resp.CreatedObjResults, objRes)
	}
	if !a.AllowPartial && anyFailed {
		if firstFailCode == 7017 {
			firstFailCode = 7019
		}
		return &pb.Msg{
			Header: &pb.Header{MsgId: msgID(req), MsgType: pb.Header_ERROR},
			Body: &pb.Body{MsgBody: &pb.Body_Error{Error: &pb.Error{
				ErrCode: firstFailCode, ErrMsg: "add failed (allow_partial=false)", ParamErrs: topErrs,
			}}},
		}
	}
	return okResp(req, pb.Header_ADD_RESP, &pb.Response{RespType: &pb.Response_AddResp{AddResp: resp}})
}

func (m *Model) handleDelete(req *pb.Msg, d *pb.Delete) *pb.Msg {
	resp := &pb.DeleteResp{}
	anyFailed := false
	var topErrs []*pb.Error_ParamError
	for _, p := range d.ObjPaths {
		objRes := &pb.DeleteResp_DeletedObjectResult{RequestedPath: p}
		if _, exists := m.vals[p]; !exists {
			// TR-369 7.4.7.3.1.3: already absent is an idempotent success with no affected paths.
			objRes.OperStatus = &pb.DeleteResp_DeletedObjectResult_OperationStatus{OperStatus: &pb.DeleteResp_DeletedObjectResult_OperationStatus_OperSuccess{
				OperSuccess: &pb.DeleteResp_DeletedObjectResult_OperationStatus_OperationSuccess{},
			}}
			resp.DeletedObjResults = append(resp.DeletedObjResults, objRes)
			continue
		}
		dd := m.defOfInstancePath(p)
		if dd == nil || !dd.multi || dd.access == pb.GetSupportedDMResp_OBJ_READ_ONLY || dd.access == pb.GetSupportedDMResp_OBJ_ADD_ONLY {
			anyFailed = true
			objRes.OperStatus = &pb.DeleteResp_DeletedObjectResult_OperationStatus{OperStatus: &pb.DeleteResp_DeletedObjectResult_OperationStatus_OperFailure{
				OperFailure: &pb.DeleteResp_DeletedObjectResult_OperationStatus_OperationFailure{ErrCode: 7024, ErrMsg: "object is not deletable"},
			}}
			topErrs = append(topErrs, &pb.Error_ParamError{ParamPath: p, ErrCode: 7024, ErrMsg: "object is not deletable"})
			resp.DeletedObjResults = append(resp.DeletedObjResults, objRes)
			continue
		}
		delete(m.vals, p)
		objRes.OperStatus = &pb.DeleteResp_DeletedObjectResult_OperationStatus{OperStatus: &pb.DeleteResp_DeletedObjectResult_OperationStatus_OperSuccess{
			OperSuccess: &pb.DeleteResp_DeletedObjectResult_OperationStatus_OperationSuccess{AffectedPaths: []string{p}},
		}}
		resp.DeletedObjResults = append(resp.DeletedObjResults, objRes)
	}
	if !d.AllowPartial && anyFailed {
		return &pb.Msg{
			Header: &pb.Header{MsgId: msgID(req), MsgType: pb.Header_ERROR},
			Body: &pb.Body{MsgBody: &pb.Body_Error{Error: &pb.Error{
				ErrCode: 7024, ErrMsg: "delete failed (allow_partial=false)", ParamErrs: topErrs,
			}}},
		}
	}
	return okResp(req, pb.Header_DELETE_RESP, &pb.Response{RespType: &pb.Response_DeleteResp{DeleteResp: resp}})
}

func (m *Model) handleOperate(req *pb.Msg, o *pb.Operate) *pb.Msg {
	res := &pb.OperateResp_OperationResult{ExecutedCommand: o.Command}
	fail := func(code uint32, text string) {
		res.OperationResp = &pb.OperateResp_OperationResult_CmdFailure{
			CmdFailure: &pb.OperateResp_OperationResult_CommandFailure{ErrCode: code, ErrMsg: text},
		}
	}
	idx := strings.LastIndex(o.Command, ".")
	if idx <= 0 {
		fail(7022, "invalid command path")
	} else {
		instPath := o.Command[:idx+1]
		cmdName := o.Command[idx+1:]
		d := m.defOfInstancePath(instPath)
		if _, ok := m.vals[instPath]; !ok || d == nil {
			fail(7022, "object instance not found")
		} else if cd := findCmdDef(d, cmdName); cd == nil {
			fail(7022, "command not found")
		} else {
			out := map[string]string{}
			for i, name := range cd.outputs {
				out[name] = strconv.Itoa(1024 * (i + 1))
			}
			res.OperationResp = &pb.OperateResp_OperationResult_ReqOutputArgs{
				ReqOutputArgs: &pb.OperateResp_OperationResult_OutputArgs{OutputArgs: out},
			}
		}
	}
	if !o.SendResp {
		return nil
	}
	return okResp(req, pb.Header_OPERATE_RESP, &pb.Response{
		RespType: &pb.Response_OperateResp{OperateResp: &pb.OperateResp{
			OperationResults: []*pb.OperateResp_OperationResult{res},
		}},
	})
}
