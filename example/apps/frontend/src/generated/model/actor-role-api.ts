// This file is auto-generated. DO NOT EDIT.

import { Role } from './role-enum';

export type ActorRoleSearchQuery = {
    // role (Role) search options
    roleEq?: Role;
    roleNe?: Role;
    roleGt?: Role;
    roleGte?: Role;
    roleLt?: Role;
    roleLte?: Role;
    roleIn?: Role[];
    roleNin?: Role[];
    roleExists?: boolean;
    // tenantId (string) search options
    tenantIdEq?: string;
    tenantIdNe?: string;
    tenantIdGt?: string;
    tenantIdGte?: string;
    tenantIdLt?: string;
    tenantIdLte?: string;
    tenantIdIn?: string[];
    tenantIdNin?: string[];
    tenantIdExists?: boolean;
    tenantIdLike?: string;
    tenantIdNlike?: string;
}
