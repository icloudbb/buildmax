import { getApiBase, requestJson } from "../../lib/api/client"
import { authHeaders } from "../../lib/api/common"
import type { ApiNeedsMeResponse } from "../../lib/api/types"

/**
 * What is waiting on the signed-in person in every Space they belong to, in
 * four bounded groups. The server owns the definition and merges the Spaces;
 * see docs/design/portal-navigation-and-space-context.md.
 */
export async function getNeedsMe(token: string): Promise<ApiNeedsMeResponse> {
  return requestJson<ApiNeedsMeResponse>(`${getApiBase()}/api/needs-me`, {
    headers: authHeaders(token),
  })
}
