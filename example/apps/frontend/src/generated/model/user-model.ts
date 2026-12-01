// This file is auto-generated. DO NOT EDIT.

import { ActorRole, ActorRoleProjection } from './actor-role-model';
import { ActorTrace, ActorTraceProjection } from './actor-trace-model';
import { CapabilityCeiling, CapabilityCeilingProjection } from './capability-ceiling-model';
import { Role } from './role-enum';

export type User = {
  id?: string;
  accountId?: string;
  actorRoles?: ActorRole[];
  allowedScopes?: string[];
  authorityRevision?: number;
  ceiling?: CapabilityCeiling;
  created?: ActorTrace;
  email?: string;
  firstName?: string;
  groupId?: string;
  language?: string;
  lastName?: string;
  role?: Role;
  tenantId?: string;
  updated?: ActorTrace;
  updatedByUser?: ActorTrace;
}

export function userAsActor(user: User) {

}

export type UserProjection = {
    id?: boolean;
    accountId?: boolean;
    actorRoles?: boolean;
		actorRolesFields?: ActorRoleProjection;
    allowedScopes?: boolean;
    authorityRevision?: boolean;
    ceiling?: boolean;
		ceilingFields?: CapabilityCeilingProjection;
    created?: boolean;
		createdFields?: ActorTraceProjection;
    email?: boolean;
    firstName?: boolean;
    groupId?: boolean;
    language?: boolean;
    lastName?: boolean;
    role?: boolean;
    tenantId?: boolean;
    updated?: boolean;
		updatedFields?: ActorTraceProjection;
    updatedByUser?: boolean;
		updatedByUserFields?: ActorTraceProjection;
}

export type UserSortParams = {
    createdAt?: -1 | 1;
    email?: -1 | 1;
    updatedAt?: -1 | 1;
}
