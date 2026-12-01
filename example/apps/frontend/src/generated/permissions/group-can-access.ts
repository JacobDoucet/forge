// This file is auto-generated. DO NOT EDIT.

import { Group } from '../model/group-model';
import { NewCanReadActorTrace, NewCanWriteActorTrace } from './actor-trace-can-access';
import { ActorRole } from '../model/actor-role-model';
import { ActorCanAccessFunc } from './actor';

type canAccessGroup<T = Group> = ActorCanAccessFunc<T> & {
    field: {
        id: ActorCanAccessFunc<Group>; 
        created: ReturnType<typeof NewCanReadActorTrace<Group>>,
        name: ActorCanAccessFunc<Group>; 
        updated: ReturnType<typeof NewCanReadActorTrace<Group>>, 
        updatedByUser: ReturnType<typeof NewCanReadActorTrace<Group>>,
    }
};

export const canReadGroup = NewCanReadGroup(
    (actorRoles: ActorRole[], obj?: Group) => {
        for (const actorRole of actorRoles) {
            switch(actorRole.role) {
            case 'Admin':
                return true;
            case 'Super':
                return true;
            case 'User':
                return true;
            }
        }
        return false;
    },
);

export const canWriteGroup = NewCanWriteGroup(
    (actorRoles: ActorRole[], obj?: Group) => {
          for (const actorRole of actorRoles) {
              switch(actorRole.role) {
              case 'Admin':
                  return true;
              case 'Super':
                  return true;
              }
          }
          return false;
    },
);

export function NewCanReadGroup<T = Group>(canAccessObj: ActorCanAccessFunc<T>): canAccessGroup<T> {
    return Object.assign(
        function (actorRoles: ActorRole[], obj?: T) {
            return canAccessObj(actorRoles, obj);
        },
        {
            field: {
                id: (_actorRoles: ActorRole[], _obj?: Group) =>  true,
                created:  NewCanReadActorTrace( (_actorRoles: ActorRole[], _obj?: Group) =>  true),
                name: (_actorRoles: ActorRole[], _obj?: Group) =>  true,
                updated:  NewCanReadActorTrace( (_actorRoles: ActorRole[], _obj?: Group) =>  true),
                updatedByUser:  NewCanReadActorTrace( (_actorRoles: ActorRole[], _obj?: Group) =>  true),
            },
        },
    );
}

export function NewCanWriteGroup<T = Group>(canAccessObj: ActorCanAccessFunc<T>): canAccessGroup<T> {
    return Object.assign(
        function (actorRoles: ActorRole[], obj?: T) {
            return canAccessObj(actorRoles, obj);
        },
        {
            field: {
                id: (_actorRoles: ActorRole[], _obj?: Group) =>  true,
                created:  NewCanWriteActorTrace( (_actorRoles: ActorRole[], _obj?: Group) =>  true),
                name: (_actorRoles: ActorRole[], _obj?: Group) =>  true,
                updated:  NewCanWriteActorTrace( (_actorRoles: ActorRole[], _obj?: Group) =>  true),
                updatedByUser:  NewCanWriteActorTrace( (_actorRoles: ActorRole[], _obj?: Group) =>  true),
            },
        },
    );
}
