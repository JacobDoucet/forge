package tenant_record;

import (
    "github.com/JacobDoucet/forge/example/apps/backend/generated/permissions"
    "github.com/JacobDoucet/forge/example/apps/backend/generated/enum_role"
    "github.com/JacobDoucet/forge/example/apps/backend/generated/coded_error"
    "fmt"
)



func (m *Model) GetTenantId() string {
    return m.TenantId
}


func GetAbacProjection(actor permissions.Actor) Projection {
    return Projection{
        TenantId: true,
    }
}

func HasWritePermissions(m Model, actor permissions.Actor) bool {
    for _, actorRole := range actor.GetActorRoles() {
        switch actorRole.Role {
        case enum_role.Super: 
            // Actor has full permissions
            return true
        case enum_role.TenantMember: 
            hasPerm := true
            hasPerm = hasPerm && m.GetTenantId() == actorRole.TenantId
            if hasPerm {
                return true
            }
            break
        }
    }
    return false
}

func ProjectReadPermissions(p Projection, actor permissions.Actor) Projection {
    return p
}

func ProjectWritePermissions(p Projection, actor permissions.Actor) Projection {
    return p
}

// Permissions on query



func ApplyActorReadPermissionsToWhereClause(actor permissions.Actor, query WhereClause) (WhereClause, error) {
     
    tenantIdIn := make(map[string]struct{})

    for _, actorRole := range actor.GetActorRoles() {
        switch actorRole.Role {
        case enum_role.Super: 
            // Actor has full permissions
            return query, nil
        case enum_role.TenantMember: 
            if actorRole.TenantId == "" {
                return query, coded_error.NewUnauthorizedError("TenantId is required for role TenantMember")
            }
            tenantIdIn[actorRole.TenantId] = struct{}{}
            break
        }
    }
    if len(tenantIdIn) == 0 {
        // If actor does not have granted permissions, return error
        return query, coded_error.NewUnauthorizedError("actor has no permissions")
    }
     
    if err := func() error {
        // If no query, return
        if len(tenantIdIn) == 0 {
            return nil
        }
        // If Eq the query, check if the actor has permissions
        if query.TenantIdEq != nil {
            if _, ok := tenantIdIn[*query.TenantIdEq]; !ok {
                return coded_error.NewUnauthorizedError(fmt.Sprintf("actor %s has no permissions to TenantId %v", actor.GetActorId(), *query.TenantIdEq))
            }
            return nil
        }
        // If filtering on a range of values, ensure the actor has permissions for all values
        if query.TenantIdIn != nil {
           l := *query.TenantIdIn
           var noPerms []string
           for _, v := range l {
                if _, ok := tenantIdIn[v]; !ok {
                    noPerms = append(noPerms, v)
                }
           }
           if len(noPerms) > 0 {
                return coded_error.NewUnauthorizedError(fmt.Sprintf("actor %s has no permissions to TenantId %v", actor.GetActorId(), noPerms))
           }
           return nil
        }
        // Only include values the actor has permissions for
        l := make([]string, 0, len(tenantIdIn))
        for k := range tenantIdIn {
            l = append(l, k)
        }
        query.TenantIdIn = &l
        return nil
    }(); err != nil {
        return query, err
    }
    
    return query, nil


}

func ApplyActorWritePermissionsToWhereClause(actor permissions.Actor, query WhereClause) (WhereClause, error) {
     
    tenantIdIn := make(map[string]struct{})

    for _, actorRole := range actor.GetActorRoles() {
        switch actorRole.Role {
        case enum_role.Super: 
            // Actor has full permissions
            return query, nil
        case enum_role.TenantMember: 
            if actorRole.TenantId == "" {
                return query, coded_error.NewUnauthorizedError("TenantId is required for role TenantMember")
            }
            tenantIdIn[actorRole.TenantId] = struct{}{}
            break
        }
    }
    if len(tenantIdIn) == 0 {
        // If actor does not have granted permissions, return error
        return query, coded_error.NewUnauthorizedError("actor has no permissions")
    }
     
    if err := func() error {
        // If no query, return
        if len(tenantIdIn) == 0 {
            return nil
        }
        // If Eq the query, check if the actor has permissions
        if query.TenantIdEq != nil {
            if _, ok := tenantIdIn[*query.TenantIdEq]; !ok {
                return coded_error.NewUnauthorizedError(fmt.Sprintf("actor %s has no permissions to TenantId %v", actor.GetActorId(), *query.TenantIdEq))
            }
            return nil
        }
        // If filtering on a range of values, ensure the actor has permissions for all values
        if query.TenantIdIn != nil {
           l := *query.TenantIdIn
           var noPerms []string
           for _, v := range l {
                if _, ok := tenantIdIn[v]; !ok {
                    noPerms = append(noPerms, v)
                }
           }
           if len(noPerms) > 0 {
                return coded_error.NewUnauthorizedError(fmt.Sprintf("actor %s has no permissions to TenantId %v", actor.GetActorId(), noPerms))
           }
           return nil
        }
        // Only include values the actor has permissions for
        l := make([]string, 0, len(tenantIdIn))
        for k := range tenantIdIn {
            l = append(l, k)
        }
        query.TenantIdIn = &l
        return nil
    }(); err != nil {
        return query, err
    }
    
    return query, nil


}
