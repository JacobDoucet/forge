// This file is auto-generated. DO NOT EDIT.

import { Account } from '../model/account-model';
import { NewCanReadActorTrace, NewCanWriteActorTrace } from './actor-trace-can-access';
import { ActorRole } from '../model/actor-role-model';
import { ActorCanAccessFunc } from './actor';

type canAccessAccount<T = Account> = ActorCanAccessFunc<T> & {
    field: {
        id: ActorCanAccessFunc<Account>; 
        created: ReturnType<typeof NewCanReadActorTrace<Account>>,
        name: ActorCanAccessFunc<Account>; 
        updated: ReturnType<typeof NewCanReadActorTrace<Account>>, 
        updatedByUser: ReturnType<typeof NewCanReadActorTrace<Account>>,
    }
};

export const canReadAccount = NewCanReadAccount(
    (actorRoles: ActorRole[], obj?: Account) => {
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

export const canWriteAccount = NewCanWriteAccount(
    (actorRoles: ActorRole[], obj?: Account) => {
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

export function NewCanReadAccount<T = Account>(canAccessObj: ActorCanAccessFunc<T>): canAccessAccount<T> {
    return Object.assign(
        function (actorRoles: ActorRole[], obj?: T) {
            return canAccessObj(actorRoles, obj);
        },
        {
            field: {
                id: (_actorRoles: ActorRole[], _obj?: Account) =>  true,
                created:  NewCanReadActorTrace( (_actorRoles: ActorRole[], _obj?: Account) =>  true),
                name: (_actorRoles: ActorRole[], _obj?: Account) =>  true,
                updated:  NewCanReadActorTrace( (_actorRoles: ActorRole[], _obj?: Account) =>  true),
                updatedByUser:  NewCanReadActorTrace( (_actorRoles: ActorRole[], _obj?: Account) =>  true),
            },
        },
    );
}

export function NewCanWriteAccount<T = Account>(canAccessObj: ActorCanAccessFunc<T>): canAccessAccount<T> {
    return Object.assign(
        function (actorRoles: ActorRole[], obj?: T) {
            return canAccessObj(actorRoles, obj);
        },
        {
            field: {
                id: (_actorRoles: ActorRole[], _obj?: Account) =>  true,
                created:  NewCanWriteActorTrace( (_actorRoles: ActorRole[], _obj?: Account) =>  true),
                name: (_actorRoles: ActorRole[], _obj?: Account) =>  true,
                updated:  NewCanWriteActorTrace( (_actorRoles: ActorRole[], _obj?: Account) =>  true),
                updatedByUser:  NewCanWriteActorTrace( (_actorRoles: ActorRole[], _obj?: Account) =>  true),
            },
        },
    );
}
