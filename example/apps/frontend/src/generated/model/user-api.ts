// This file is auto-generated. DO NOT EDIT.

import { User, UserProjection } from './user-model';
import { Account, AccountProjection } from './account-model';
import { Group, GroupProjection } from './group-model';
import { ActorRoleSearchQuery } from './actor-role-api';
import { ActorTraceSearchQuery } from './actor-trace-api';
import { CapabilityCeilingSearchQuery } from './capability-ceiling-api';
import { Role } from './role-enum';

export type UserWithRefs = {
    user: User;
    account?: Account;
    group?: Group;
}

export type UserWithRefsProjection = UserProjection & {
    Account?: AccountProjection;
    Group?: GroupProjection;
}

export type SelectUserByIdQuery = {
    id: string;
}

export type SelectUserByEmailIdxQuery = {
    email: string;
}

export type UserSearchQuery = {
    // id (Ref<User>) search options
    idEq?: string;
    idIn?: string[];
    idNin?: string[];
    idExists?: boolean;
    // accountId (Ref<Account>) search options
    accountIdEq?: string;
    accountIdIn?: string[];
    accountIdNin?: string[];
    accountIdExists?: boolean;
    // actorRoles (List<ActorRole>) search options
    actorRoles?: ActorRoleSearchQuery;
    actorRolesEmpty?: boolean;
    // allowedScopes (List<string>) search options
    allowedScopesEq?: string;
    allowedScopesNe?: string;
    allowedScopesGt?: string;
    allowedScopesGte?: string;
    allowedScopesLt?: string;
    allowedScopesLte?: string;
    allowedScopesIn?: string[];
    allowedScopesNin?: string[];
    allowedScopesExists?: boolean;
    allowedScopesLike?: string;
    allowedScopesNlike?: string;
    allowedScopesEmpty?: boolean;
    // authorityRevision (int64) search options
    authorityRevisionEq?: number;
    authorityRevisionNe?: number;
    authorityRevisionGt?: number;
    authorityRevisionGte?: number;
    authorityRevisionLt?: number;
    authorityRevisionLte?: number;
    authorityRevisionIn?: number[];
    authorityRevisionNin?: number[];
    authorityRevisionExists?: boolean;
    // ceiling (CapabilityCeiling) search options
    ceiling?: CapabilityCeilingSearchQuery;
    // created (ActorTrace) search options
    created?: ActorTraceSearchQuery;
    // email (string) search options
    emailEq?: string;
    emailNe?: string;
    emailGt?: string;
    emailGte?: string;
    emailLt?: string;
    emailLte?: string;
    emailIn?: string[];
    emailNin?: string[];
    emailExists?: boolean;
    emailLike?: string;
    emailNlike?: string;
    // firstName (string) search options
    firstNameEq?: string;
    firstNameNe?: string;
    firstNameGt?: string;
    firstNameGte?: string;
    firstNameLt?: string;
    firstNameLte?: string;
    firstNameIn?: string[];
    firstNameNin?: string[];
    firstNameExists?: boolean;
    firstNameLike?: string;
    firstNameNlike?: string;
    // groupId (Ref<Group>) search options
    groupIdEq?: string;
    groupIdIn?: string[];
    groupIdNin?: string[];
    groupIdExists?: boolean;
    // language (string) search options
    languageEq?: string;
    languageNe?: string;
    languageGt?: string;
    languageGte?: string;
    languageLt?: string;
    languageLte?: string;
    languageIn?: string[];
    languageNin?: string[];
    languageExists?: boolean;
    languageLike?: string;
    languageNlike?: string;
    // lastName (string) search options
    lastNameEq?: string;
    lastNameNe?: string;
    lastNameGt?: string;
    lastNameGte?: string;
    lastNameLt?: string;
    lastNameLte?: string;
    lastNameIn?: string[];
    lastNameNin?: string[];
    lastNameExists?: boolean;
    lastNameLike?: string;
    lastNameNlike?: string;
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
    // updated (ActorTrace) search options
    updated?: ActorTraceSearchQuery;
    // updatedByUser (ActorTrace) search options
    updatedByUser?: ActorTraceSearchQuery;
}
